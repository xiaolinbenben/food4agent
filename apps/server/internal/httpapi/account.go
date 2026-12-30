package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/dchest/captcha"
	"github.com/gin-gonic/gin"
)

const accountCookie = "account_session"

func registerAccountRoutes(engine *gin.RouterGroup, api *API) {
	engine.POST("/accounts/register", api.register)
	engine.POST("/accounts/login", api.login)
	engine.POST("/accounts/logout", api.logout)
	engine.GET("/accounts/session", api.session)
	engine.GET("/accounts/email/captcha", api.emailCaptcha)
	engine.POST("/accounts/email/request", api.requestEmailVerification)
	engine.POST("/accounts/email/verify", api.verifyEmail)
	engine.GET("/skills", api.listSkills)
	engine.POST("/skills", api.createSkill)
	engine.GET("/skills/:name", api.skillDetail)
	engine.POST("/skills/:name/update", api.updateSkill)
	engine.POST("/skills/:name/delete", api.deleteSkill)
	engine.POST("/skills/:name/draft", api.saveDraft)
	engine.POST("/skills/:name/upload", api.uploadSkill)
	engine.POST("/skills/:name/publish", api.publishSkill)
	engine.GET("/skills/:name/versions", api.skillVersions)
	engine.POST("/skills/:name/rollback", api.rollbackSkill)
	engine.GET("/token", api.token)
	engine.POST("/token/reset", api.resetToken)
	engine.GET("/installations", api.listInstallations)
	engine.POST("/installations", api.saveInstallation)
}

func (a *API) register(c *gin.Context) {
	var req struct {
		UserID   string `json:"user_id"`
		Nickname string `json:"nickname"`
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	account, err := a.accounts.Create(c.Request.Context(), req.UserID, req.Nickname, req.Password, req.Email)
	if err != nil {
		respondError(c, err)
		return
	}
	if _, err := a.tokens.Ensure(c.Request.Context(), account.ID); err != nil {
		respondError(c, err)
		return
	}
	writeAccountSession(c, a.key, account.ID)
	response.OK(c, accountView(account))
}

func (a *API) login(c *gin.Context) {
	var req struct {
		UserID   string `json:"user_id"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	account, err := a.accounts.Authenticate(c.Request.Context(), req.UserID, req.Password)
	if err != nil {
		respondError(c, err)
		return
	}
	writeAccountSession(c, a.key, account.ID)
	response.OK(c, accountView(account))
}

func (a *API) logout(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(accountCookie, "", -1, "/", "", false, true)
	response.OK(c, gin.H{})
}

func (a *API) session(c *gin.Context) {
	account, ok := a.currentAccount(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "未登录")
		return
	}
	response.OK(c, accountView(account))
}

func accountView(account model.Account) gin.H {
	return gin.H{"user_id": account.UserID, "nickname": account.Nickname, "email": account.Email, "email_verified": account.EmailVerifiedAt != nil}
}

func (a *API) emailCaptcha(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id := captcha.NewLen(4)
	var image bytes.Buffer
	if err := captcha.WriteImage(&image, id, 240, 80); err != nil {
		response.Error(c, http.StatusInternalServerError, "验证码生成失败")
		return
	}
	response.OK(c, gin.H{
		"captcha_id": id,
		"image":      "data:image/png;base64," + base64.StdEncoding.EncodeToString(image.Bytes()),
	})
}

func (a *API) requestEmailVerification(c *gin.Context) {
	account, ok := a.requireAccount(c)
	if !ok {
		return
	}
	var req struct {
		Email        string `json:"email"`
		CaptchaID    string `json:"captcha_id"`
		CaptchaValue string `json:"captcha_value"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.CaptchaID) == "" || !captcha.VerifyString(req.CaptchaID, req.CaptchaValue) {
		response.Error(c, http.StatusBadRequest, "图片验证码错误或已失效，请刷新后重试")
		return
	}
	email := strings.TrimSpace(req.Email)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 255 || strings.ContainsAny(email, "\r\n") {
		response.Error(c, http.StatusBadRequest, "请填写有效邮箱")
		return
	}
	values, err := a.settings.Values(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "无法读取邮件配置")
		return
	}
	mailConfig := config.MailConfigFromValues(values)
	if !validMailConfig(mailConfig) {
		response.Error(c, http.StatusServiceUnavailable, "此站点未配置邮件投递，请联系管理员")
		return
	}
	code, err := randomVerificationCode()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "验证邮件暂时无法发送")
		return
	}
	if err := a.verifications.Issue(c.Request.Context(), account.ID, email, store.HashVerificationCode(code), time.Now().Add(30*time.Minute), time.Now()); err != nil {
		if err == store.ErrVerificationRateLimit {
			response.Error(c, http.StatusTooManyRequests, "验证邮件发送过于频繁，请稍后再试")
			return
		}
		response.Error(c, http.StatusInternalServerError, "验证邮件暂时无法发送")
		return
	}
	if err := sendNotification(c.Request.Context(), mailConfig, emailRequest{
		To: email, Subject: "food4agent 邮箱验证码", Body: "你的 food4agent 邮箱验证码是：" + code + "\n\n验证码 30 分钟内有效。",
	}); err != nil {
		response.Error(c, http.StatusBadGateway, "邮件服务器未确认接收")
		return
	}
	response.OK(c, gin.H{"email": email})
}

func (a *API) verifyEmail(c *gin.Context) {
	account, ok := a.requireAccount(c)
	if !ok {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !isVerificationCode(req.Code) {
		response.Error(c, http.StatusBadRequest, "请输入 6 位邮箱验证码")
		return
	}
	verified, err := a.verifications.Consume(c.Request.Context(), account.ID, store.HashVerificationCode(req.Code), time.Now())
	if err != nil {
		if err == store.ErrNotFound {
			response.Error(c, http.StatusBadRequest, "验证码错误或已过期")
			return
		}
		response.Error(c, http.StatusInternalServerError, "邮箱验证失败")
		return
	}
	response.OK(c, accountView(verified))
}

func randomVerificationCode() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", value.Int64()), nil
}

func isVerificationCode(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func writeAccountSession(c *gin.Context, key string, id uint) {
	payload := fmt.Sprintf("%d|%d", id, time.Now().Add(sessionTTL).Unix())
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(accountCookie, signSession(key, payload), int(sessionTTL.Seconds()), "/", "", false, true)
}

func currentAccountID(c *gin.Context, key string) (uint, bool) {
	raw, err := c.Cookie(accountCookie)
	if err != nil {
		return 0, false
	}
	payload, ok := openSession(key, raw)
	if !ok {
		return 0, false
	}
	idText, expiryText, found := strings.Cut(payload, "|")
	if !found {
		return 0, false
	}
	id, err := strconv.ParseUint(idText, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	expiry, err := strconv.ParseInt(expiryText, 10, 64)
	if err != nil || time.Now().Unix() > expiry {
		return 0, false
	}
	return uint(id), true
}

func (a *API) currentAccount(c *gin.Context) (model.Account, bool) {
	id, ok := currentAccountID(c, a.key)
	if !ok {
		return model.Account{}, false
	}
	account, err := a.accounts.ByID(c.Request.Context(), id)
	if err != nil {
		return model.Account{}, false
	}
	return account, true
}

func (a *API) requireAccount(c *gin.Context) (model.Account, bool) {
	account, ok := a.currentAccount(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "未登录")
		return model.Account{}, false
	}
	return account, true
}
