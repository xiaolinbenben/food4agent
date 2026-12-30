package ops

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"food4agent/apps/agents/internal/client"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestAlertAndRecovery(t *testing.T) {
	var messages []string
	old := client.HTTP.Transport
	defer func() { client.HTTP.Transport = old }()
	client.HTTP.Transport = transport(func(r *http.Request) (*http.Response, error) {
		data, _ := io.ReadAll(r.Body)
		messages = append(messages, string(data))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0}`))}, nil
	})
	a := Agent{Bot: Feishu{Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/mock", Secret: "test"}}
	failure := errors.New("故障")
	for _, e := range []error{failure, nil, failure, failure, failure, nil, nil} {
		a.Check(context.Background(), "首页", e)
	}
	if len(messages) != 2 || !strings.Contains(messages[0], "告警") || !strings.Contains(messages[1], "已恢复") {
		t.Fatal(messages)
	}
}

func TestReportPeriods(t *testing.T) {
	s := summary(client.Dashboard{Today: "2026-11-02", Metrics: []client.Metric{{Day: "2026-10-31", Kind: "download", Count: 1}, {Day: "2026-11-01", Kind: "download", Count: 3}, {Day: "2026-11-02", Kind: "download", Count: 6}}}, 1)
	if !strings.Contains(s, "下载 3（前期 1）") {
		t.Fatal(s)
	}
}
