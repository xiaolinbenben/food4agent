package ops

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"food4agent/apps/agents/internal/client"
)

type Feishu struct{ Webhook, Secret string }

func (f Feishu) Send(ctx context.Context, text string) error {
	if !strings.HasPrefix(f.Webhook, "https://open.feishu.cn/open-apis/bot/v2/hook/") {
		return errors.New("未配置有效飞书机器人")
	}
	message := map[string]any{"msg_type": "text", "content": map[string]string{"text": "food4agent · " + text}}
	if f.Secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(ts+"\n"+f.Secret))
		message["timestamp"] = ts
		message["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", f.Webhook, bytes.NewReader(data))
	if err != nil {
		return errors.New("飞书地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	raw, err := client.Fetch(req, 64<<10)
	if err != nil {
		return err
	}
	var result struct{ Code *int }
	if json.Unmarshal(raw, &result) != nil || result.Code == nil || *result.Code != 0 {
		return errors.New("飞书未确认投递")
	}
	return nil
}
