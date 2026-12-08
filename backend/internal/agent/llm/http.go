package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

// maxErrorBody 是错误响应读取上限，避免供应商返回大段 HTML 把日志撑爆。
const maxErrorBody = 4 << 10

// doJSON 发送 JSON 请求并解析响应；429/5xx/网络错误按配置重试。
func doJSON(ctx context.Context, client *http.Client, method, url string, headers map[string]string, payload, out any, cfg Config) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化 LLM 请求失败: %w", err)
	}

	attempts := cfg.MaxRetries + 1
	for attempt := 1; attempt <= attempts; attempt++ {
		resp, err := sendJSON(ctx, client, method, url, headers, body)
		if err != nil {
			if attempt < attempts && retryableNetErr(ctx, err) {
				waitRetry(ctx, attempt, 0)
				continue
			}
			return mapNetErr(ctx, err)
		}

		data, readErr := readBody(resp, cfg.MaxResponseBytes)
		if readErr != nil {
			if attempt < attempts {
				waitRetry(ctx, attempt, 0)
				continue
			}
			return errcode.ErrLLMUnavailable.WithCause(readErr)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return decodeSuccess(data, out)
		}

		mapped := mapHTTPStatus(resp.StatusCode, data)
		if attempt < attempts && retryableStatus(resp.StatusCode) {
			waitRetry(ctx, attempt, retryAfter(resp.Header.Get("Retry-After")))
			continue
		}
		return mapped
	}
	return errcode.ErrLLMUnavailable
}

// sendJSON 构造并发送一次请求。
func sendJSON(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("构造 LLM 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return client.Do(req)
}

// readBody 读取并关闭响应体，防止连接泄漏。
func readBody(resp *http.Response, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	_ = resp.Body.Close()
	return data, err
}

// decodeSuccess 解析 2xx 响应；out 为 nil 表示不关心响应体。
func decodeSuccess(data []byte, out any) error {
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errcode.ErrLLMBadResponse.WithCause(err)
	}
	return nil
}

// doStream 发起流式请求；一旦拿到 2xx 响应就不再重试。
func doStream(ctx context.Context, client *http.Client, url string, headers map[string]string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化 LLM 请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("构造 LLM 流式请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, mapNetErr(ctx, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		_ = resp.Body.Close()
		return nil, mapHTTPStatus(resp.StatusCode, data)
	}
	return resp, nil
}

// retryableStatus 判断 HTTP 状态是否值得重试。
func retryableStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// retryableNetErr 判断网络错误是否值得重试；上下文取消不重试。
func retryableNetErr(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	return !errors.Is(err, context.Canceled)
}

// waitRetry 按指数退避等待，尊重上下文取消。
func waitRetry(ctx context.Context, attempt int, retryAfter time.Duration) {
	delay := retryAfter
	if delay <= 0 {
		delay = time.Duration(1<<attempt) * 200 * time.Millisecond
	}
	if delay > 5*time.Second {
		delay = 5 * time.Second
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// retryAfter 解析 Retry-After 秒数。
func retryAfter(raw string) time.Duration {
	if raw == "" {
		return 0
	}
	var seconds int
	if _, err := fmt.Sscanf(raw, "%d", &seconds); err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// mapHTTPStatus 把供应商 HTTP 状态翻译成业务错误。
func mapHTTPStatus(status int, body []byte) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return errcode.ErrLLMAuth.WithCause(fmt.Errorf("供应商返回 %d: %s", status, trimBody(body)))
	case status == http.StatusTooManyRequests:
		return errcode.ErrLLMRateLimited.WithCause(fmt.Errorf("供应商返回 %d", status))
	case status >= 500:
		return errcode.ErrLLMUnavailable.WithCause(fmt.Errorf("供应商返回 %d: %s", status, trimBody(body)))
	default:
		return errcode.ErrLLMBadResponse.WithCause(fmt.Errorf("供应商返回 %d: %s", status, trimBody(body)))
	}
}

// mapNetErr 把网络错误翻译成超时或不可用。
func mapNetErr(ctx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errcode.ErrLLMTimeout.WithCause(err)
	}
	if errors.Is(err, context.Canceled) {
		return errcode.ErrLLMTimeout.WithCause(err)
	}
	return errcode.ErrLLMUnavailable.WithCause(err)
}

// trimBody 截断错误响应，只用于内部 cause，不返回前端。
func trimBody(body []byte) string {
	if len(body) > maxErrorBody {
		body = body[:maxErrorBody]
	}
	return string(body)
}
