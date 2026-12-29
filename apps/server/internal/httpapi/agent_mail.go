package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
)

type emailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Send    bool   `json:"send"`
}

func validMailbox(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && !strings.ContainsAny(value, "\r\n")
}

func agentEmail(settings store.SettingStore, deliver func(context.Context, config.MailConfig, emailRequest) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var req emailRequest
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10))
		decoder.DisallowUnknownFields()
		if c.ContentType() != "application/json" || decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF ||
			!validMailbox(req.To) || strings.TrimSpace(req.Subject) == "" || strings.ContainsAny(req.Subject, "\r\n") ||
			len([]rune(req.Subject)) > 120 || strings.TrimSpace(req.Body) == "" || len([]rune(req.Body)) > 2000 {
			response.Error(c, http.StatusBadRequest, "请提交 JSON，包含单个邮箱、120 字以内的单行主题和 2000 字以内的正文")
			return
		}
		if !req.Send {
			params := url.Values{"subject": {req.Subject}, "body": {req.Body}}
			link := "mailto:" + url.PathEscape(req.To) + "?" + strings.ReplaceAll(params.Encode(), "+", "%20")
			response.OK(c, gin.H{"sent": false, "mailto": link})
			return
		}
		values, err := settings.Values(c.Request.Context())
		if err != nil {
			response.Error(c, http.StatusServiceUnavailable, "无法读取邮件配置")
			return
		}
		cfg := config.MailConfigFromValues(values)
		if cfg.Address == "" || cfg.Username == "" || cfg.Password == "" || !validMailbox(cfg.From) {
			response.Error(c, http.StatusServiceUnavailable, "此站点未配置邮件投递，请使用草稿模式")
			return
		}
		if err := deliver(c.Request.Context(), cfg, req); err != nil {
			response.Error(c, http.StatusBadGateway, "邮件服务器未确认接收")
			return
		}
		response.OK(c, gin.H{"sent": true})
	}
}

// Use authenticated SMTP submission with mandatory STARTTLS.
func sendNotification(ctx context.Context, cfg config.MailConfig, req emailRequest) error {
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, host)); err != nil {
		return err
	}
	if err := client.Mail(cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(req.To); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		cfg.From, req.To, time.Now().Format(time.RFC1123Z), mime.QEncoding.Encode("UTF-8", req.Subject)); err != nil {
		return err
	}
	body := quotedprintable.NewWriter(w)
	if _, err := io.WriteString(body, req.Body); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	return w.Close()
}
