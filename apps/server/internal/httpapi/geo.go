package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"food4agent/apps/server/internal/alipay"
	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxProductURL = 2048
	maxShortText  = 80
	maxEffectNote = 500
	maxAICount    = 1_000_000_000
)

func registerGeoRoutes(engine *gin.Engine, admin *gin.RouterGroup, api *API, campaigns store.CampaignStore, settings store.SettingStore, payments store.PaymentStore) {
	private := func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		c.Next()
	}
	geo := engine.Group("/api/geo", private)
	geo.GET("/plans", func(c *gin.Context) {
		values, err := settings.Values(c.Request.Context())
		if err != nil {
			respondError(c, err)
			return
		}
		plans := make([]gin.H, 0, len(model.Plans()))
		for _, plan := range model.Plans() {
			if err := setPrice(&plan, values); err != nil {
				respondError(c, err)
				return
			}
			plans = append(plans, gin.H{
				"code": plan.Code, "name": plan.Name, "description": plan.Description,
				"price_text": model.PriceText(plan.AmountCents), "amount_cents": plan.AmountCents,
			})
		}
		response.OK(c, gin.H{"plans": plans})
	})
	// GEO 使用平台账号会话。支付宝通知不携带用户 cookie，单独验签。
	owned := func(fn func(*gin.Context, model.Account)) gin.HandlerFunc {
		return func(c *gin.Context) {
			if api.key == "" {
				response.Error(c, 503, "账号服务未配置")
				return
			}
			account, ok := api.requireAccount(c)
			if ok {
				fn(c, account)
			}
		}
	}
	geo.POST("/campaigns", owned(func(c *gin.Context, account model.Account) {
		if account.Email != "" && account.EmailVerifiedAt == nil {
			response.Error(c, http.StatusForbidden, "请先绑定并验证邮箱，再提交 GEO 订单")
			return
		}
		values, err := settings.Values(c.Request.Context())
		if err != nil {
			respondError(c, err)
			return
		}
		client, base, err := payments.Client(c.Request.Context())
		if err != nil {
			respondError(c, err)
			return
		}
		payment := geoPayment{client, base + "/api/geo/payment/alipay/notify", base + "/api/geo/pay/return"}
		createCampaign(c, campaigns, payment, values, account)
	}))
	geo.GET("/campaigns", owned(func(c *gin.Context, account model.Account) {
		page := parsePositiveInt(c.Query("page"), 1)
		if page > 1_000_000 {
			response.Error(c, 400, "页码无效")
			return
		}
		rows, more, err := campaigns.ListForOwner(c.Request.Context(), account.ID, page)
		if err != nil {
			respondError(c, err)
			return
		}
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			items = append(items, campaignSummary(row))
		}
		response.OK(c, gin.H{"campaigns": items, "page": page, "has_more": more})
	}))
	geo.GET("/campaigns/:code", owned(func(c *gin.Context, account model.Account) {
		row, ok := loadOwnedCampaign(c, campaigns, account.ID)
		if ok {
			response.OK(c, campaignJSON(row))
		}
	}))
	geo.POST("/campaigns/:code/contact", owned(func(c *gin.Context, account model.Account) {
		saveCampaignContact(c, campaigns, account.ID)
	}))
	geo.POST("/campaigns/:code/details", owned(func(c *gin.Context, account model.Account) {
		saveCampaignDetails(c, campaigns, account.ID)
	}))
	admin.GET("/payment", private, func(c *gin.Context) {
		row, err := payments.Get(c.Request.Context())
		if err != nil {
			respondError(c, err)
			return
		}
		response.OK(c, gin.H{"config": row, "configured": row.Secret != ""})
	})
	admin.POST("/payment", private, func(c *gin.Context) {
		var req struct {
			model.PaymentConfig
			PrivateKey string `json:"private_key"`
		}
		if c.ShouldBindJSON(&req) != nil {
			response.Error(c, 400, "请求格式错误")
			return
		}
		row, err := payments.Save(c.Request.Context(), req.PaymentConfig, req.PrivateKey)
		if err != nil {
			respondError(c, err)
			return
		}
		response.OK(c, gin.H{"config": row, "configured": true})
	})
	paymentClient := func(c *gin.Context) *alipay.Client {
		client, _, err := payments.Client(c.Request.Context())
		if err != nil {
			log.Printf("读取支付宝配置失败: %v", err)
			return nil
		}
		return client
	}
	geo.GET("/pay/return", func(c *gin.Context) { handlePayReturn(c, campaigns, paymentClient(c)) })
	notify := func(c *gin.Context) { handleAlipayNotify(c, campaigns, paymentClient(c)) }
	geo.POST("/payment/alipay/notify", notify)
	engine.POST("/api/alipay/notify", private, notify)
	orders := admin.Group("/geo", private)
	orders.GET("/campaigns", func(c *gin.Context) {
		rows, err := campaigns.List(c.Request.Context())
		if err != nil {
			respondError(c, err)
			return
		}
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			item := adminCampaignJSON(row.Campaign)
			item["user_id"] = row.UserID
			items = append(items, item)
		}
		response.OK(c, gin.H{"campaigns": items})
	})
	orders.POST("/campaigns/effect", func(c *gin.Context) { updateCampaignEffect(c, campaigns) })
}

type geoPayment struct {
	client       *alipay.Client
	notify, back string
}

func setPrice(plan *model.Plan, values map[string]string) error {
	if raw := strings.TrimSpace(values["geo.price."+plan.Code]); raw != "" {
		cents, err := model.ParseCents(raw)
		if err != nil || cents <= 0 {
			return errors.New("GEO 套餐价格配置无效")
		}
		plan.AmountCents = cents
	}
	return nil
}

type createCampaignRequest struct {
	WikiConsent   bool   `json:"wiki_consent"`
	ProductURL    string `json:"product_url"`
	ProductName   string `json:"product_name"`
	Industry      string `json:"industry"`
	Market        string `json:"market"`
	Supplement    string `json:"supplement"`
	Plan          string `json:"plan"`
	ExpectedPrice *int64 `json:"expected_cents"`
	ExpectedUser  string `json:"expected_user"`
}

func createCampaign(c *gin.Context, campaigns store.CampaignStore, payment geoPayment, values map[string]string, account model.Account) {
	if payment.client == nil {
		response.Error(c, http.StatusServiceUnavailable, "未配置支付宝")
		return
	}
	var req createCampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	input, message := normalizeCampaignInput(req)
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	if err := setPrice(&input.Plan, values); err != nil {
		respondError(c, err)
		return
	}
	if req.ExpectedPrice != nil && *req.ExpectedPrice != input.Plan.AmountCents || req.ExpectedUser != "" && req.ExpectedUser != account.UserID {
		response.Error(c, 409, "当前账号或套餐价格已变更，请刷新页面后重新确认")
		return
	}
	row, payURL, err := insertCampaign(c, campaigns, payment, input, account.ID)
	if err != nil {
		log.Printf("创建 GEO 订单失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.OK(c, gin.H{
		"public_code": row.PublicCode,
		"effect_path": "/geo/effect/" + row.PublicCode,
		"pay_url":     payURL,
	})
}

type campaignInput struct {
	WikiConsent bool
	ProductURL  string
	ProductName string
	Industry    string
	Market      string
	Supplement  string
	Plan        model.Plan
}

func normalizeCampaignInput(req createCampaignRequest) (campaignInput, string) {
	productURL := strings.TrimSpace(req.ProductURL)
	if productURL != "" {
		var message string
		productURL, message = cleanProductURL(productURL)
		if message != "" {
			return campaignInput{}, message
		}
	}
	productName, message := cleanOptional(req.ProductName, maxShortText, "产品名称")
	if message != "" {
		return campaignInput{}, message
	}
	industry, message := cleanOptional(req.Industry, maxShortText, "所属行业")
	if message != "" {
		return campaignInput{}, message
	}
	supplement, message := cleanOptional(req.Supplement, maxEffectNote, "补充信息")
	if message != "" {
		return campaignInput{}, message
	}
	market := strings.TrimSpace(req.Market)
	switch market {
	case "", model.MarketDomestic, model.MarketGlobal:
	default:
		return campaignInput{}, "市场区域只能选择国内或全球"
	}
	if productURL == "" && productName == "" && industry == "" && market == "" && supplement == "" {
		return campaignInput{}, "请填写产品链接或产品信息"
	}
	plan, ok := model.FindPlan(strings.TrimSpace(req.Plan))
	if !ok {
		return campaignInput{}, "请选择套餐"
	}
	return campaignInput{
		WikiConsent: req.WikiConsent,
		ProductURL:  productURL,
		ProductName: productName,
		Industry:    industry,
		Market:      market,
		Supplement:  supplement,
		Plan:        plan,
	}, ""
}

func cleanProductURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "请填写产品链接"
	}
	if utf8.RuneCountInString(raw) > maxProductURL || strings.ContainsAny(raw, " \t\r\n") {
		return "", "产品链接过长或格式不正确"
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "产品链接需要以 http:// 或 https:// 开头"
	}
	return raw, ""
}

func cleanOptional(raw string, max int, label string) (string, string) {
	raw = strings.TrimSpace(raw)
	if utf8.RuneCountInString(raw) > max {
		return "", label + "过长"
	}
	return raw, ""
}

func insertCampaign(c *gin.Context, campaigns store.CampaignStore, payment geoPayment, input campaignInput, ownerID uint) (model.Campaign, string, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		code, err := randomHex(8)
		if err != nil {
			return model.Campaign{}, "", err
		}
		tradeNo, err := newOutTradeNo()
		if err != nil {
			return model.Campaign{}, "", err
		}
		payURL, err := payment.client.PagePayURL(alipay.PagePayRequest{
			OutTradeNo:  tradeNo,
			TotalAmount: model.FormatAlipayAmount(input.Plan.AmountCents),
			Subject:     input.Plan.Subject,
			NotifyURL:   payment.notify,
			ReturnURL:   payment.back,
		}, time.Now())
		if err != nil {
			return model.Campaign{}, "", err
		}
		row := model.Campaign{
			WikiConsent: input.WikiConsent,
			OwnerID:     ownerID,
			PublicCode:  code,
			OutTradeNo:  tradeNo,
			ProductURL:  input.ProductURL,
			ProductName: input.ProductName,
			Industry:    input.Industry,
			Market:      input.Market,
			Supplement:  input.Supplement,
			Plan:        input.Plan.Code,
			PlanName:    input.Plan.Name,
			AmountCents: input.Plan.AmountCents,
			Status:      model.CampaignPending,
		}
		last = campaigns.Create(c.Request.Context(), &row)
		if last == nil {
			return row, payURL, nil
		}
		if !store.IsUniqueViolation(last) {
			return model.Campaign{}, "", last
		}
	}
	return model.Campaign{}, "", last
}

func loadOwnedCampaign(c *gin.Context, campaigns store.CampaignStore, ownerID uint) (model.Campaign, bool) {
	code := strings.ToLower(c.Param("code"))
	if !validPublicCode(code) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return model.Campaign{}, false
	}
	row, err := campaigns.ByPublicCodeForOwner(c.Request.Context(), code, ownerID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return model.Campaign{}, false
	}
	if err != nil {
		log.Printf("查询 GEO 效果失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return model.Campaign{}, false
	}
	return row, true
}

func handlePayReturn(c *gin.Context, campaigns store.CampaignStore, client *alipay.Client) {
	if client == nil {
		response.Error(c, http.StatusServiceUnavailable, "未配置支付宝")
		return
	}
	values := c.Request.URL.Query()
	if err := client.Verify(values); err != nil {
		response.Error(c, http.StatusBadRequest, "支付宝回跳验签失败")
		return
	}
	row, err := applyPayment(c, campaigns, client, values, false)
	if err != nil {
		writePaymentError(c, err)
		return
	}
	c.Redirect(http.StatusFound, "/geo/effect/"+row.PublicCode)
}

func handleAlipayNotify(c *gin.Context, campaigns store.CampaignStore, client *alipay.Client) {
	// 支付宝要求通知响应正文是 success 或 fail，不能用统一 JSON。
	if client == nil {
		c.String(http.StatusOK, "fail")
		return
	}
	if err := c.Request.ParseForm(); err != nil {
		c.String(http.StatusOK, "fail")
		return
	}
	values := c.Request.PostForm
	if err := client.Verify(values); err != nil {
		log.Printf("支付宝通知验签失败")
		c.String(http.StatusOK, "fail")
		return
	}
	if values.Get("app_id") != client.AppID {
		c.String(http.StatusOK, "fail")
		return
	}
	status := values.Get("trade_status")
	if status != "TRADE_SUCCESS" && status != "TRADE_FINISHED" {
		c.String(http.StatusOK, "success")
		return
	}
	if _, err := applyPayment(c, campaigns, client, values, true); err != nil {
		log.Printf("支付宝通知处理失败: %v", err)
		c.String(http.StatusOK, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}

func applyPayment(c *gin.Context, campaigns store.CampaignStore, client *alipay.Client, values url.Values, paid bool) (model.Campaign, error) {
	if values.Get("app_id") != client.AppID {
		return model.Campaign{}, errAlipayAppID
	}
	outTradeNo := strings.TrimSpace(values.Get("out_trade_no"))
	if outTradeNo == "" {
		return model.Campaign{}, gorm.ErrRecordNotFound
	}
	tradeNo := strings.TrimSpace(values.Get("trade_no"))
	amount := strings.TrimSpace(values.Get("total_amount"))
	if paid {
		if tradeNo == "" || amount == "" {
			return model.Campaign{}, errAlipayTrade
		}
		cents, err := model.ParseCents(amount)
		if err != nil {
			return model.Campaign{}, store.ErrAmountMismatch
		}
		if err := campaigns.MarkPaid(c.Request.Context(), outTradeNo, tradeNo, cents); err != nil {
			return model.Campaign{}, err
		}
	}
	return campaigns.ByOutTradeNo(c.Request.Context(), outTradeNo)
}

var (
	errAlipayAppID = errors.New("支付宝应用不匹配")
	errAlipayTrade = errors.New("支付宝交易参数不完整")
)

func writePaymentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
	case errors.Is(err, store.ErrAmountMismatch):
		response.Error(c, http.StatusBadRequest, "支付金额不一致")
	case errors.Is(err, errAlipayAppID), errors.Is(err, errAlipayTrade):
		response.Error(c, http.StatusBadRequest, "支付宝回跳参数不正确")
	default:
		log.Printf("处理支付宝回跳失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

type updateEffectRequest struct {
	ID              uint   `json:"id"`
	AIViewCount     int64  `json:"ai_view_count"`
	AICitationCount int64  `json:"ai_citation_count"`
	EffectNote      string `json:"effect_note"`
}

func updateCampaignEffect(c *gin.Context, campaigns store.CampaignStore) {
	var req updateEffectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.ID == 0 {
		response.Error(c, http.StatusBadRequest, "请选择订单")
		return
	}
	if req.AIViewCount < 0 || req.AICitationCount < 0 {
		response.Error(c, http.StatusBadRequest, "次数不能为负数")
		return
	}
	if req.AIViewCount > maxAICount || req.AICitationCount > maxAICount {
		response.Error(c, http.StatusBadRequest, "次数过大")
		return
	}
	note, message := cleanOptional(req.EffectNote, maxEffectNote, "运营说明")
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	err := campaigns.UpdateEffect(c.Request.Context(), req.ID, req.AIViewCount, req.AICitationCount, note)
	if errors.Is(err, store.ErrNotPaid) {
		response.Error(c, http.StatusBadRequest, "订单未付款，不能录入效果")
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return
	}
	if err != nil {
		log.Printf("录入 GEO 效果失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.OK(c, gin.H{})
}

type contactRequest struct {
	ContactType  string `json:"contact_type"`
	ContactValue string `json:"contact_value"`
}

type campaignDetailsRequest struct {
	ProductName string `json:"product_name"`
	Industry    string `json:"industry"`
	Market      string `json:"market"`
	Supplement  string `json:"supplement"`
}

func saveCampaignContact(c *gin.Context, campaigns store.CampaignStore, ownerID uint) {
	code := strings.ToLower(c.Param("code"))
	if !validPublicCode(code) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return
	}
	var req contactRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	contactType, contactValue, message := cleanContact(req.ContactType, req.ContactValue)
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	err := campaigns.UpdateContact(c.Request.Context(), code, ownerID, contactType, contactValue)
	if errors.Is(err, store.ErrNotPaid) {
		response.Error(c, http.StatusBadRequest, "付款成功后才能填写联系方式")
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return
	}
	if err != nil {
		log.Printf("保存联系方式失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	if row, ok := loadOwnedCampaign(c, campaigns, ownerID); ok {
		response.OK(c, campaignJSON(row))
	}
}

func saveCampaignDetails(c *gin.Context, campaigns store.CampaignStore, ownerID uint) {
	code := strings.ToLower(c.Param("code"))
	if !validPublicCode(code) {
		response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
		return
	}
	var req campaignDetailsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	productName, message := cleanOptional(req.ProductName, maxShortText, "产品名称")
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	industry, message := cleanOptional(req.Industry, maxShortText, "所属行业")
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	supplement, message := cleanOptional(req.Supplement, maxEffectNote, "补充信息")
	if message != "" {
		response.Error(c, http.StatusBadRequest, message)
		return
	}
	market := strings.TrimSpace(req.Market)
	switch market {
	case "", model.MarketDomestic, model.MarketGlobal:
	default:
		response.Error(c, http.StatusBadRequest, "市场区域只能选择国内或全球")
		return
	}
	if err := campaigns.UpdateDetails(c.Request.Context(), code, ownerID, productName, industry, market, supplement); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, "找不到这条 GEO 记录")
			return
		}
		log.Printf("保存 GEO 产品信息失败: %v", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	if row, ok := loadOwnedCampaign(c, campaigns, ownerID); ok {
		response.OK(c, campaignJSON(row))
	}
}

func cleanContact(kind, value string) (string, string, string) {
	kind = strings.TrimSpace(kind)
	value = strings.TrimSpace(value)
	switch kind {
	case model.ContactEmail:
		if value == "" || utf8.RuneCountInString(value) > maxShortText || strings.ContainsAny(value, " \t\r\n") || strings.Count(value, "@") != 1 {
			return "", "", "请填写有效的邮箱"
		}
		name, domain, _ := strings.Cut(value, "@")
		if name == "" || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
			return "", "", "请填写有效的邮箱"
		}
		return kind, value, ""
	case model.ContactPhone:
		if value == "" || utf8.RuneCountInString(value) > maxShortText {
			return "", "", "请填写有效的电话"
		}
		digits := 0
		for _, r := range value {
			switch {
			case r >= '0' && r <= '9':
				digits++
			case r == '+' || r == '-' || r == ' ':
			default:
				return "", "", "请填写有效的电话"
			}
		}
		if digits < 6 || digits > 20 || strings.Count(value, "+") > 1 || (strings.Contains(value, "+") && !strings.HasPrefix(value, "+")) {
			return "", "", "请填写有效的电话"
		}
		return kind, value, ""
	default:
		return "", "", "请选择邮箱或电话"
	}
}

func campaignSummary(row model.Campaign) gin.H {
	name := row.PlanName
	if name == "" {
		plan, _ := model.FindPlan(row.Plan)
		name = plan.Name
	}
	return gin.H{
		"public_code": row.PublicCode, "product_url": row.ProductURL, "product_name": row.ProductName,
		"plan": row.Plan, "plan_name": name, "amount_text": model.PriceText(row.AmountCents),
		"status": row.Status, "status_text": statusText(row.Status),
		"ai_view_count": row.AIViewCount, "ai_citation_count": row.AICitationCount,
		"effect_path": "/geo/effect/" + row.PublicCode, "created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
	}
}

func campaignJSON(row model.Campaign) gin.H {
	data := campaignSummary(row)
	data["industry"] = row.Industry
	data["market"] = row.Market
	data["market_text"] = marketText(row.Market)
	data["supplement"] = row.Supplement
	data["contact_type"] = row.ContactType
	data["contact_value"] = row.ContactValue
	data["contact_text"] = contactText(row.ContactType, row.ContactValue)
	data["effect_note"] = row.EffectNote
	return data
}

func adminCampaignJSON(row model.Campaign) gin.H {
	data := campaignJSON(row)
	data["wiki_consent"] = row.WikiConsent
	data["id"] = row.ID
	data["amount_cents"] = row.AmountCents
	data["amount_text"] = model.PriceText(row.AmountCents)
	data["out_trade_no"] = row.OutTradeNo
	data["alipay_trade_no"] = row.AlipayTradeNo
	if row.PaidAt != nil {
		data["paid_at"] = row.PaidAt
	}
	return data
}

func marketText(market string) string {
	switch market {
	case model.MarketDomestic:
		return "国内"
	case model.MarketGlobal:
		return "全球"
	default:
		return "未选择"
	}
}

func contactText(kind, value string) string {
	switch kind {
	case model.ContactEmail:
		return "邮箱 " + value
	case model.ContactPhone:
		return "电话 " + value
	default:
		return ""
	}
}

func statusText(status string) string {
	if status == model.CampaignPaid {
		return "已付款，人工运营中"
	}
	return "待付款"
}

func validPublicCode(code string) bool {
	if len(code) != 16 {
		return false
	}
	for _, r := range code {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			continue
		}
		return false
	}
	return true
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func newOutTradeNo() (string, error) {
	suffix, err := randomHex(8)
	if err != nil {
		return "", err
	}
	return "geo" + time.Now().Format("20060102150405") + suffix, nil
}
