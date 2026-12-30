// Package alipay 生成支付宝电脑网站支付链接，并校验支付宝回传签名。
package alipay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const DefaultGateway = "https://openapi.alipay.com/gateway.do"

var shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

// Client 使用应用私钥签名，使用支付宝公钥验签。这两把密钥不是一对。
type Client struct {
	AppID      string
	Gateway    string
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
}

type PagePayRequest struct {
	OutTradeNo  string
	TotalAmount string
	Subject     string
	NotifyURL   string
	ReturnURL   string
}

func New(appID, privateKey, publicKey, gateway string) (*Client, error) {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(gateway) == "" {
		return nil, errors.New("支付宝参数不完整")
	}
	priv, err := parsePrivateKey(privateKey)
	if err != nil {
		return nil, errors.New("支付宝应用私钥无法解析")
	}
	if priv.N.BitLen() < 2048 {
		return nil, errors.New("支付宝应用私钥长度不足")
	}
	pub, err := parsePublicKey(publicKey)
	if err != nil {
		return nil, errors.New("支付宝公钥无法解析")
	}
	if pub.N.BitLen() < 2048 {
		return nil, errors.New("支付宝公钥长度不足")
	}
	parsed, err := url.Parse(strings.TrimSpace(gateway))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("支付宝网关必须是 https 地址")
	}
	return &Client{
		AppID:      strings.TrimSpace(appID),
		Gateway:    strings.TrimSpace(gateway),
		privateKey: priv,
		publicKey:  pub,
	}, nil
}

// PagePayURL 返回支付宝电脑网站支付地址。浏览器打开后进入支付宝收银台。
func (c *Client) PagePayURL(req PagePayRequest, now time.Time) (string, error) {
	if !validTradeNo(req.OutTradeNo) || !validAmount(req.TotalAmount) || !validHTTPURL(req.NotifyURL) || !validHTTPURL(req.ReturnURL) {
		return "", errors.New("支付宝下单参数不正确")
	}
	if req.Subject == "" || utf8.RuneCountInString(req.Subject) > 256 {
		return "", errors.New("支付宝订单标题不正确")
	}
	biz, err := json.Marshal(map[string]string{
		"out_trade_no": req.OutTradeNo,
		"total_amount": req.TotalAmount,
		"subject":      req.Subject,
		"product_code": "FAST_INSTANT_TRADE_PAY",
	})
	if err != nil {
		return "", err
	}
	values := url.Values{}
	values.Set("app_id", c.AppID)
	values.Set("method", "alipay.trade.page.pay")
	values.Set("format", "JSON")
	values.Set("charset", "utf-8")
	values.Set("sign_type", "RSA2")
	values.Set("timestamp", now.In(shanghai).Format("2006-01-02 15:04:05"))
	values.Set("version", "1.0")
	values.Set("notify_url", req.NotifyURL)
	values.Set("return_url", req.ReturnURL)
	values.Set("biz_content", string(biz))
	sign, err := c.Sign(values)
	if err != nil {
		return "", err
	}
	values.Set("sign", sign)
	return c.Gateway + "?" + values.Encode(), nil
}

func (c *Client) Sign(values url.Values) (string, error) {
	sum := sha256.Sum256([]byte(signContent(values, true)))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.privateKey, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func (c *Client) Verify(values url.Values) error {
	sign := values.Get("sign")
	if sign == "" {
		return errors.New("缺少支付宝签名")
	}
	if signType := values.Get("sign_type"); signType != "" && signType != "RSA2" {
		return errors.New("支付宝签名类型不正确")
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(sign, " ", "+"))
	if err != nil {
		return errors.New("支付宝签名无法解析")
	}
	sum := sha256.Sum256([]byte(signContent(values, false)))
	if err := rsa.VerifyPKCS1v15(c.publicKey, crypto.SHA256, sum[:], decoded); err != nil {
		return errors.New("支付宝签名校验失败")
	}
	return nil
}

// 网关请求包含 sign_type，支付宝通知和同步返回的验签原文排除它。
func signContent(values url.Values, request bool) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "sign" || (!request && key == "sign_type") || values.Get(key) == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, key := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(values.Get(key))
	}
	return b.String()
}

func parsePrivateKey(raw string) (*rsa.PrivateKey, error) {
	der, err := decodeKey(raw)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("不是 RSA 私钥")
	}
	return key, nil
}

func parsePublicKey(raw string) (*rsa.PublicKey, error) {
	der, err := decodeKey(raw)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PublicKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("不是 RSA 公钥")
	}
	return key, nil
}

func decodeKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, `\n`, "\n")
	if raw == "" {
		return nil, errors.New("密钥为空")
	}
	if strings.Contains(raw, "BEGIN") {
		block, _ := pem.Decode([]byte(raw))
		if block == nil {
			return nil, errors.New("密钥格式不正确")
		}
		return block.Bytes, nil
	}
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		default:
			return r
		}
	}, raw)
	der, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, err
	}
	return der, nil
}

func validTradeNo(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func validAmount(raw string) bool {
	whole, frac, ok := strings.Cut(raw, ".")
	if !ok || whole == "" || len(frac) != 2 || raw == "0.00" {
		return false
	}
	if len(whole) > 1 && whole[0] == '0' {
		return false
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func validHTTPURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}
