package alipay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPagePayURLVerifies(t *testing.T) {
	client := testClient(t)
	payURL, err := client.PagePayURL(PagePayRequest{
		OutTradeNo:  "geo20261125120000abcdef0123456789",
		TotalAmount: "59.90",
		Subject:     "EasyGEO 基础效果运营",
		NotifyURL:   "https://geo.example.com/api/alipay/notify",
		ReturnURL:   "https://geo.example.com/api/geo/pay/return",
	}, time.Date(2026, 11, 25, 4, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(payURL)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "https" || !strings.HasPrefix(payURL, DefaultGateway+"?") {
		t.Fatalf("pay url = %s", payURL)
	}
	values, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	if sign, err := client.Sign(values); err != nil || sign != values.Get("sign") || !strings.Contains(signContent(values, true), "sign_type=RSA2") {
		t.Fatal("invalid gateway request signature")
	}
	if values.Get("timestamp") != "2026-11-25 12:00:00" {
		t.Fatalf("timestamp = %q", values.Get("timestamp"))
	}
	var biz map[string]string
	if err := json.Unmarshal([]byte(values.Get("biz_content")), &biz); err != nil {
		t.Fatal(err)
	}
	if biz["total_amount"] != "59.90" || biz["product_code"] != "FAST_INSTANT_TRADE_PAY" || biz["subject"] != "EasyGEO 基础效果运营" {
		t.Fatalf("biz = %#v", biz)
	}
	values.Set("total_amount", "0.01")
	if sign, err := client.Sign(values); err != nil || sign == values.Get("sign") {
		t.Fatal("tampered query verified")
	}
}

func TestParseKeyFormats(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	privRaw := base64.StdEncoding.EncodeToString(privDER)
	pubRaw := base64.StdEncoding.EncodeToString(pubDER)
	escaped := strings.ReplaceAll(privPEM, "\n", `\n`)
	for _, privateKey := range []string{privPEM, privRaw, escaped} {
		for _, publicKey := range []string{pubPEM, pubRaw} {
			if _, err := New("2021000000000000", privateKey, publicKey, DefaultGateway); err != nil {
				t.Fatalf("New(%q, %q) error = %v", cut(privateKey), cut(publicKey), err)
			}
		}
	}
}

func TestRejectsShortKey(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	_, err = New("app", base64.StdEncoding.EncodeToString(privDER), base64.StdEncoding.EncodeToString(pubDER), DefaultGateway)
	if err == nil {
		t.Fatal("1024-bit key was accepted")
	}
}

func testClient(t *testing.T) *Client {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(
		"2021000000000000",
		base64.StdEncoding.EncodeToString(privDER),
		base64.StdEncoding.EncodeToString(pubDER),
		DefaultGateway,
	)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func cut(value string) string {
	if len(value) > 24 {
		return value[:24]
	}
	return value
}
