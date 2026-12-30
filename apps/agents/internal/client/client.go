package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

type Client struct{ Base, Token string }
type Job struct {
	Name              string
	Paused, Requested bool
}
type Run struct {
	ID                                      uint
	Job, Slot, Status, Result, Rules, Model string
	Started                                 time.Time
	Tokens                                  int
}
type Status struct {
	Jobs []Job
	Runs []Run
}
type Metric struct {
	Day, Kind, Name string
	Count           int64
}
type Skill struct {
	Name, Source, Revision, Status, Category string
}
type Dashboard struct {
	Today   string
	Skills  []Skill
	Metrics []Metric
	Events  []struct{ Name, Action, Day string }
}

var HTTP = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type httpError int

func (status httpError) Error() string { return fmt.Sprintf("HTTP %d", status) }

// Only repeat reads. Writes use a server-side claim, version check or quota.
func Fetch(req *http.Request, limit int64) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		res, err := HTTP.Do(req)
		if err == nil {
			if res.StatusCode == 200 {
				data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
				res.Body.Close()
				if err != nil || int64(len(data)) > limit {
					return nil, errors.New("响应读取失败或超出限制")
				}
				return data, nil
			}
			res.Body.Close()
			err = httpError(res.StatusCode)
			if res.StatusCode < 500 {
				return nil, err
			}
		} else {
			err = errors.New("连接失败或超时")
		}
		if attempt > 0 || req.Method != "GET" {
			return nil, err
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(time.Second):
		}
	}
}

func (c Client) call(ctx context.Context, path, typ string, body io.Reader, out any) error {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.Base, "/")+path, body)
	if err != nil {
		return errors.New("网站地址无效")
	}
	if strings.HasPrefix(path, "/backend-api/agents/") {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Content-Type", typ)
	req.Header.Set("User-Agent", "food4agent-ops")
	data, err := Fetch(req, 32<<20)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if strings.HasPrefix(path, "/registry/") {
		return json.Unmarshal(data, out)
	}
	env := struct {
		Success bool
		Data    any
	}{Data: out}
	if err = json.Unmarshal(data, &env); err != nil || !env.Success {
		return fmt.Errorf("%s: 网站响应无效", path)
	}
	return nil
}

func (c Client) Get(ctx context.Context, path string, out any) error {
	return c.call(ctx, path, "", nil, out)
}

func (c Client) Post(ctx context.Context, path string, input, out any) error {
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	return c.call(ctx, "/backend-api/agents/"+path, "application/json", bytes.NewReader(data), out)
}

func (c Client) Upload(ctx context.Context, fields, files map[string]string) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return "", err
		}
	}
	for path, contents := range files {
		if err := w.WriteField("path", path); err != nil {
			return "", err
		}
		f, err := w.CreateFormFile("file", "file")
		if err != nil {
			return "", err
		}
		if _, err := io.WriteString(f, contents); err != nil {
			return "", err
		}
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	var res struct{ Action string }
	err := c.call(ctx, "/backend-api/agents/skills/publish", w.FormDataContentType(), &buf, &res)
	if errors.Is(err, httpError(http.StatusConflict)) {
		return "skip", nil
	}
	return res.Action, err
}
