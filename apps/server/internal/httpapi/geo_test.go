package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"food4agent/apps/server/internal/alipay"
)

func TestGeoPlansAndCreateRequiresAlipay(t *testing.T) {
	handler := testHandler(t)
	owner := registerAccount(t, handler, "geo-owner", "password123")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/geo/plans", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"price_text":"59.9"`) || !strings.Contains(recorder.Body.String(), `"price_text":"399"`) || !strings.Contains(recorder.Body.String(), `"price_text":"999"`) {
		t.Fatalf("plans status = %d, body %s", recorder.Code, recorder.Body.String())
	}

	recorder = callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"product_url":"https://example.com","plan":"basic"}`, owner)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "未配置支付宝") {
		t.Fatalf("create without alipay status = %d, body %s", recorder.Code, recorder.Body.String())
	}
}

func TestGeoCreateRequiresVerifiedEmailForNewAccounts(t *testing.T) {
	handler, _ := geoHandler(t)
	recorder := postJSON(handler, "/backend-api/accounts/register", `{"user_id":"email-owner","nickname":"email-owner","password":"password123","email":"owner@example.com"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("register status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	cookie := recorder.Result().Cookies()[0].Name + "=" + recorder.Result().Cookies()[0].Value
	if got := callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"product_url":"https://example.com","plan":"basic"}`, cookie); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "验证邮箱") {
		t.Fatalf("unverified create status = %d body = %s", got.Code, got.Body.String())
	}
	captcha := callJSON(handler, http.MethodGet, "/backend-api/accounts/email/captcha", "", "")
	if captcha.Code != http.StatusOK || !strings.Contains(captcha.Body.String(), "captcha_id") || !strings.Contains(captcha.Body.String(), "data:image/png;base64,") {
		t.Fatalf("captcha response = %d body = %s", captcha.Code, captcha.Body.String())
	}
	if got := callJSON(handler, http.MethodPost, "/backend-api/accounts/email/request", `{"email":"owner@example.com","captcha_id":"invalid","captcha_value":"000000"}`, cookie); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid captcha status = %d body = %s", got.Code, got.Body.String())
	}
}

func TestCreateCampaignValidatesAndPays(t *testing.T) {
	handler, client := geoHandler(t)
	owner := registerAccount(t, handler, "geo-owner", "password123")
	cases := []struct {
		body string
		want string
	}{
		{body: `{}`, want: "请填写产品链接或产品信息"},
		{body: `{"product_url":"javascript:alert(1)","plan":"basic"}`, want: "产品链接需要以 http:// 或 https:// 开头"},
		{body: `{"product_url":"https://user:pass@example.com","plan":"basic"}`, want: "产品链接需要以 http:// 或 https:// 开头"},
		{body: `{"product_url":"https://example.com","market":"eu","plan":"basic"}`, want: "市场区域只能选择国内或全球"},
		{body: `{"product_url":"https://example.com","plan":"enterprise"}`, want: "请选择套餐"},
		{body: `{"product_url":"https://example.com","product_name":"` + strings.Repeat("名", 81) + `","plan":"basic"}`, want: "产品名称过长"},
	}
	for _, test := range cases {
		recorder := callJSON(handler, http.MethodPost, "/api/geo/campaigns", test.body, owner)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), test.want) {
			t.Fatalf("body %s status = %d, response %s", test.body, recorder.Code, recorder.Body.String())
		}
	}

	recorder := callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"product_url":"  https://example.com/item  ","product_name":" 示例 ","industry":"软件","market":" domestic ","plan":"basic","owner_id":9999,"expected_user":"geo-owner","expected_cents":5990}`, owner)
	payload := decodeData[struct {
		PublicCode string `json:"public_code"`
		EffectPath string `json:"effect_path"`
		PayURL     string `json:"pay_url"`
	}](t, recorder)
	if payload.EffectPath != "/geo/effect/"+payload.PublicCode || !strings.HasPrefix(payload.PayURL, alipay.DefaultGateway+"?") {
		t.Fatalf("create payload = %+v", payload)
	}
	values := mustPayValues(t, payload.PayURL)

	if values.Get("notify_url") != "https://geo.example.com/api/geo/payment/alipay/notify" || values.Get("return_url") != "https://geo.example.com/api/geo/pay/return" {
		t.Fatalf("pay values = %v", values)
	}
	var biz map[string]string
	if err := json.Unmarshal([]byte(values.Get("biz_content")), &biz); err != nil {
		t.Fatal(err)
	}
	if biz["total_amount"] != "59.90" || biz["subject"] != "EasyGEO 基础效果运营" {
		t.Fatalf("biz = %#v", biz)
	}

	effect := callJSON(handler, http.MethodGet, "/api/geo/campaigns/"+payload.PublicCode, "", owner)
	if effect.Code != http.StatusOK || strings.Contains(effect.Body.String(), "out_trade_no") || !strings.Contains(effect.Body.String(), `"status":"pending"`) || !strings.Contains(effect.Body.String(), "示例") {
		t.Fatalf("effect status = %d, body %s", effect.Code, effect.Body.String())
	}

	bad := signedAlipayForm(t, client, biz["out_trade_no"], "2026000000001", "59.90", "TRADE_SUCCESS")
	bad.Set("total_amount", "1.00")
	bad.Del("sign_type")
	sign, err := client.Sign(bad)
	if err != nil {
		t.Fatal(err)
	}
	bad.Set("sign", sign)
	bad.Set("sign_type", "RSA2")
	notify := postForm(handler, "/api/alipay/notify", bad)
	if notify.Code != http.StatusOK || notify.Body.String() != "fail" {
		t.Fatalf("bad amount notify = %d %s", notify.Code, notify.Body.String())
	}

	unsigned := signedAlipayForm(t, client, biz["out_trade_no"], "2026000000001", "59.90", "TRADE_SUCCESS")
	unsigned.Set("sign", "not-a-signature")
	notify = postForm(handler, "/api/alipay/notify", unsigned)
	if notify.Body.String() != "fail" {
		t.Fatalf("bad sign notify = %s", notify.Body.String())
	}

	waiting := signedAlipayForm(t, client, biz["out_trade_no"], "2026000000001", "59.90", "WAIT_BUYER_PAY")
	notify = postForm(handler, "/api/alipay/notify", waiting)
	if notify.Body.String() != "success" {
		t.Fatalf("waiting notify = %s", notify.Body.String())
	}
	effect = callJSON(handler, http.MethodGet, "/api/geo/campaigns/"+payload.PublicCode, "", owner)
	if !strings.Contains(effect.Body.String(), `"status":"pending"`) {
		t.Fatalf("still pending body %s", effect.Body.String())
	}

	paid := signedAlipayForm(t, client, biz["out_trade_no"], "2026000000001", "59.90", "TRADE_SUCCESS")
	notify = postForm(handler, "/api/geo/payment/alipay/notify", paid)
	if notify.Body.String() != "success" {
		t.Fatalf("paid notify = %s", notify.Body.String())
	}
	notify = postForm(handler, "/api/alipay/notify", paid)
	if notify.Body.String() != "success" {
		t.Fatalf("repeat notify = %s", notify.Body.String())
	}

	effect = callJSON(handler, http.MethodGet, "/api/geo/campaigns/"+payload.PublicCode, "", owner)
	if !strings.Contains(effect.Body.String(), `"status":"paid"`) || !strings.Contains(effect.Body.String(), "已付款，人工运营中") {
		t.Fatalf("paid effect = %s", effect.Body.String())
	}

	anonymous := postJSON(handler, "/backend-api/admin/geo/campaigns/effect", `{"id":1,"ai_view_count":3,"ai_citation_count":1,"effect_note":"豆包已引用"}`)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous update = %d %s", anonymous.Code, anonymous.Body.String())
	}
	cookies := loginAdmin(t, handler)
	list := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/backend-api/admin/geo/campaigns", nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	handler.ServeHTTP(list, request)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"user_id":"geo-owner"`) || !strings.Contains(list.Body.String(), payload.PublicCode) || !strings.Contains(list.Body.String(), "/geo/effect/") {
		t.Fatalf("admin list = %d %s", list.Code, list.Body.String())
	}
	var listed struct {
		Data struct {
			Campaigns []struct {
				ID uint `json:"id"`
			} `json:"campaigns"`
		} `json:"data"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Data.Campaigns) != 1 {
		t.Fatalf("campaigns = %+v", listed.Data.Campaigns)
	}
	update := postJSON(handler, "/backend-api/admin/geo/campaigns/effect", fmt.Sprintf(`{"id":%d,"ai_view_count":12,"ai_citation_count":3,"effect_note":"豆包引用 2 次"}`, listed.Data.Campaigns[0].ID), cookies...)
	if update.Code != http.StatusOK {
		t.Fatalf("update = %d %s", update.Code, update.Body.String())
	}
	effect = callJSON(handler, http.MethodGet, "/api/geo/campaigns/"+payload.PublicCode, "", owner)
	if !strings.Contains(effect.Body.String(), `"ai_view_count":12`) || !strings.Contains(effect.Body.String(), `"ai_citation_count":3`) || !strings.Contains(effect.Body.String(), "豆包引用 2 次") {
		t.Fatalf("updated effect = %s", effect.Body.String())
	}
	contact := callJSON(handler, http.MethodPost, "/api/geo/campaigns/"+payload.PublicCode+"/contact", `{"contact_type":"email","contact_value":"owner@example.com"}`, owner)
	if contact.Code != http.StatusOK || !strings.Contains(contact.Body.String(), `"contact_text":"邮箱 owner@example.com"`) {
		t.Fatalf("contact = %d %s", contact.Code, contact.Body.String())
	}
	details := callJSON(handler, http.MethodPost, "/api/geo/campaigns/"+payload.PublicCode+"/details", `{"product_name":"更新后的产品","industry":"软件","market":"global","supplement":"补充卖点"}`, owner)
	if details.Code != http.StatusOK || !strings.Contains(details.Body.String(), `"product_name":"更新后的产品"`) || !strings.Contains(details.Body.String(), `"market":"global"`) {
		t.Fatalf("details = %d %s", details.Code, details.Body.String())
	}
	other := registerAccount(t, handler, "other-user", "password123")
	detail := "/api/geo/campaigns/" + payload.PublicCode
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/geo/campaigns", ""}, {"POST", "/api/geo/campaigns", `{}`},
		{"GET", detail, ""}, {"POST", detail + "/contact", `{"contact_type":"phone","contact_value":"13800138000"}`},
		{"POST", detail + "/details", `{"product_name":"越权修改"}`},
	} {
		if r := callJSON(handler, req.method, req.path, req.body, ""); r.Code != 401 {
			t.Fatalf("anonymous %s %s: %d", req.method, req.path, r.Code)
		}
		if strings.HasPrefix(req.path, detail) {
			if r := callJSON(handler, req.method, req.path, req.body, other); r.Code != 404 || strings.Contains(r.Body.String(), "owner@example.com") {
				t.Fatalf("other account %s: %d %s", req.path, r.Code, r.Body.String())
			}
		}
	}
	for _, cookie := range []string{owner, other} {
		r := callJSON(handler, "GET", "/api/geo/campaigns", "", cookie)
		if r.Code != 200 || r.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(r.Body.String(), payload.PublicCode) != (cookie == owner) || strings.Contains(r.Body.String(), "contact_value") {
			t.Fatalf("account list %d %s", r.Code, r.Body.String())
		}
	}
	if r := callJSON(handler, "GET", detail, "", owner); !strings.Contains(r.Body.String(), "owner@example.com") {
		t.Fatal("owner contact changed")
	}
	changed := signedAlipayForm(t, client, biz["out_trade_no"], "different", "59.90", "TRADE_SUCCESS")
	if r := postForm(handler, "/api/geo/payment/alipay/notify", changed); r.Body.String() != "fail" {
		t.Fatal("conflicting trade accepted")
	}

}

func TestCreateCampaignWithProductInfo(t *testing.T) {
	handler, _ := geoHandler(t)
	owner := registerAccount(t, handler, "geo-info-owner", "password123")
	recorder := callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"wiki_consent":true,"product_name":"南锣鼓巷川菜馆","supplement":"主营川菜和工作日午餐，服务北京东城区顾客。","plan":"basic"}`, owner)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"public_code"`) {
		t.Fatalf("product info create = %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestPayReturnRedirects(t *testing.T) {
	handler, client := geoHandler(t)
	owner := registerAccount(t, handler, "geo-owner", "password123")
	recorder := callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"product_url":"https://example.com/global","market":"global","plan":"manual"}`, owner)
	payload := decodeData[struct {
		PublicCode string `json:"public_code"`
		PayURL     string `json:"pay_url"`
	}](t, recorder)
	values := mustPayValues(t, payload.PayURL)
	var biz map[string]string
	if err := json.Unmarshal([]byte(values.Get("biz_content")), &biz); err != nil {
		t.Fatal(err)
	}
	form := signedAlipayForm(t, client, biz["out_trade_no"], "2026000000002", "999.00", "")
	form.Del("trade_status")
	form.Del("sign_type")
	sign, err := client.Sign(form)
	if err != nil {
		t.Fatal(err)
	}
	form.Set("sign", sign)
	form.Set("sign_type", "RSA2")
	returned := httptest.NewRecorder()
	handler.ServeHTTP(returned, httptest.NewRequest(http.MethodGet, "/api/geo/pay/return?"+form.Encode(), nil))
	if returned.Code != http.StatusFound || returned.Header().Get("Location") != "/geo/effect/"+payload.PublicCode {
		t.Fatalf("return status = %d location %s body %s", returned.Code, returned.Header().Get("Location"), returned.Body.String())
	}
	effect := callJSON(handler, http.MethodGet, "/api/geo/campaigns/"+payload.PublicCode, "", owner)
	if !strings.Contains(effect.Body.String(), `"status":"pending"`) || !strings.Contains(effect.Body.String(), "全球") {
		t.Fatalf("effect after return = %s", effect.Body.String())
	}
}

func TestUnpaidEffectCannotBeEdited(t *testing.T) {
	handler, _ := geoHandler(t)
	owner := registerAccount(t, handler, "geo-owner", "password123")
	recorder := callJSON(handler, http.MethodPost, "/api/geo/campaigns", `{"product_url":"https://example.com","plan":"agent"}`, owner)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "399.00") {
		t.Fatalf("agent create = %d %s", recorder.Code, recorder.Body.String())
	}
	cookies := loginAdmin(t, handler)
	update := postJSON(handler, "/backend-api/admin/geo/campaigns/effect", `{"id":1,"ai_view_count":1,"ai_citation_count":1}`, cookies...)
	if update.Code != http.StatusBadRequest || !strings.Contains(update.Body.String(), "订单未付款") {
		t.Fatalf("unpaid update = %d %s", update.Code, update.Body.String())
	}
	var created struct {
		Data struct {
			PublicCode string `json:"public_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	contact := callJSON(handler, http.MethodPost, "/api/geo/campaigns/"+created.Data.PublicCode+"/contact", `{"contact_type":"phone","contact_value":"13800138000"}`, owner)
	if contact.Code != http.StatusBadRequest || !strings.Contains(contact.Body.String(), "付款成功后才能填写联系方式") {
		t.Fatalf("unpaid contact = %d %s", contact.Code, contact.Body.String())
	}
}

func geoHandler(t *testing.T) (http.Handler, *alipay.Client) {
	t.Helper()
	cfg, client := geoConfig(t)
	h := testHandler(t)
	savePayment(t, h, cfg, 200)
	return h, client
}

type paymentRequest struct {
	AppID      string `json:"app_id"`
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	Gateway    string `json:"gateway"`
	PublicURL  string `json:"public_url"`
}

func savePayment(t *testing.T, h http.Handler, cfg paymentRequest, want int) {
	t.Helper()
	body, _ := json.Marshal(cfg)
	r := postJSON(h, "/backend-api/admin/payment", string(body), loginAdmin(t, h)...)
	if r.Code != want || cfg.PrivateKey != "" && strings.Contains(r.Body.String(), cfg.PrivateKey) {
		t.Fatalf("save payment: status=%d", r.Code)
	}
}

func TestGeoSettingsAndConfirmation(t *testing.T) {
	handler := testHandler(t)
	owner := registerAccount(t, handler, "geo-owner", "password123")
	admin := loginAdmin(t, handler)
	cfg, _ := geoConfig(t)
	for _, method := range []string{"GET", "POST"} {
		if r := callJSON(handler, method, "/backend-api/admin/payment", "{}", ""); r.Code != 401 {
			t.Fatal("unauthenticated payment configuration")
		}
	}
	savePayment(t, handler, cfg, 200)
	update := cfg
	update.PrivateKey = ""
	update.PublicURL = "https://food4agent.com"
	savePayment(t, handler, update, 200)
	update.PublicURL = "https://invalid.example.com/path"
	savePayment(t, handler, update, 400)
	update = cfg
	update.PrivateKey = "invalid-private-key"
	savePayment(t, handler, update, 400)
	if r := postJSON(handler, "/backend-api/admin/settings", `{"key":"geo.price.basic","value":"12.34"}`, admin...); r.Code != 200 {
		t.Fatal("save price")
	}
	req := httptest.NewRequest("GET", "/backend-api/admin/payment", nil)
	for _, cookie := range admin {
		req.AddCookie(cookie)
	}
	r := httptest.NewRecorder()
	handler.ServeHTTP(r, req)
	if r.Code != 200 || strings.Contains(r.Body.String(), cfg.PrivateKey) || !strings.Contains(r.Body.String(), `"configured":true`) || !strings.Contains(r.Body.String(), "food4agent.com") || strings.Contains(r.Body.String(), "private_key") {
		t.Fatal("private key masking")
	}
	if r := postJSON(handler, "/backend-api/admin/settings", `{"key":"geo.price.basic","value":"-1"}`, admin...); r.Code != 400 {
		t.Fatal("accepted invalid price")
	}
	if r := callJSON(handler, "GET", "/api/geo/plans", "", ""); !strings.Contains(r.Body.String(), `"amount_cents":1234`) {
		t.Fatal("public price")
	}
	for _, key := range []string{`"expected_user":"other"`, `"expected_cents":5990`} {
		r := callJSON(handler, "POST", "/api/geo/campaigns", `{"product_url":"https://example.com","plan":"basic",`+key+`}`, owner)
		if r.Code != 409 {
			t.Fatalf("stale confirmation %d", r.Code)
		}
	}
	r = callJSON(handler, "POST", "/api/geo/campaigns", `{"product_url":"https://example.com","plan":"basic","expected_cents":1234}`, owner)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "12.34") {
		t.Fatalf("payment settings %d", r.Code)
	}
}

func geoConfig(t *testing.T) (paymentRequest, *alipay.Client) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	appID := "2021000000000000"
	privateText := base64.StdEncoding.EncodeToString(privateDER)
	publicText := base64.StdEncoding.EncodeToString(publicDER)
	client, err := alipay.New(appID, privateText, publicText, alipay.DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	return paymentRequest{
		AppID:      appID,
		PrivateKey: privateText,
		PublicKey:  publicText,
		Gateway:    alipay.DefaultGateway,
		PublicURL:  "https://geo.example.com",
	}, client
}

func postJSON(handler http.Handler, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func postForm(handler http.Handler, path string, values url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeData[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    T      `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || payload.Message != "" {
		t.Fatalf("body = %s", recorder.Body.String())
	}
	return payload.Data
}

func mustPayValues(t *testing.T, payURL string) url.Values {
	t.Helper()
	parsed, err := url.Parse(payURL)
	if err != nil {
		t.Fatal(err)
	}
	values, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func signedAlipayForm(t *testing.T, client *alipay.Client, outTradeNo, tradeNo, amount, status string) url.Values {
	t.Helper()
	values := url.Values{}
	values.Set("app_id", client.AppID)
	values.Set("out_trade_no", outTradeNo)
	values.Set("trade_no", tradeNo)
	values.Set("total_amount", amount)
	values.Set("trade_status", status)
	values.Set("charset", "utf-8")
	sign, err := client.Sign(values)
	values.Set("sign_type", "RSA2")
	if err != nil {
		t.Fatal(err)
	}
	values.Set("sign", sign)
	return values
}

func loginAdmin(t *testing.T, handler http.Handler) []*http.Cookie {
	t.Helper()
	recorder := postJSON(handler, "/backend-api/admin/login", `{"username":"admin","password":"test-admin-password"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	return recorder.Result().Cookies()
}
