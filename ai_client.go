package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	maxAIResponseBytes = 4 << 20
	maxAIStreamBytes   = 8 << 20
)

type aiConn struct {
	Provider string
	Endpoint string
	Model    string
	Key      string
	Vision   bool
}

func (c aiConn) IsMagpie() bool {
	return c.Provider == "" || c.Provider == "magpie"
}

type aiMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type aiChatRequest struct {
	Model           string      `json:"model"`
	Messages        []aiMessage `json:"messages"`
	Stream          bool        `json:"stream"`
	MaxTokens       int         `json:"max_tokens,omitempty"`
	ReasoningEffort string      `json:"reasoning_effort,omitempty"`
	Reasoning       *struct {
		Effort string `json:"effort"`
	} `json:"reasoning,omitempty"`
}

type aiFailureKind uint8

const (
	aiFailureUnknown aiFailureKind = iota
	aiFailureAuth
	aiFailurePermission
	aiFailureNotFound
	aiFailureRateLimit
	aiFailureBadRequest
	aiFailureServer
	aiFailureNetwork
	aiFailureMagpieDown
	aiFailureTimeout
	aiFailureProtocol
)

type aiFailure struct {
	kind aiFailureKind
	msg  string
}

func (e *aiFailure) Error() string { return e.msg }

var errAIModelsUnsupported = errors.New("该服务不提供模型列表")

var aiStreamIdleTimeout = 45 * time.Second

var aiHTTPClient = &http.Client{
	Transport: sharedAITransport,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("重定向次数过多")
		}
		if len(via) == 0 {
			return nil
		}
		first := via[0]
		if first.URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errors.New("拒绝从 HTTPS 降级到 HTTP")
		}
		if req.URL.Host != first.URL.Host {
			if first.Method != http.MethodGet && first.Method != http.MethodHead ||
				first.Header.Get("Authorization") != "" {
				return errors.New("拒绝携带认证或正文的跨站重定向，请直接填写最终地址")
			}
		}
		return nil
	},
}

func StreamAI(ctx context.Context, conn aiConn, system, user, effort string, onDelta func(string)) (string, error) {
	return streamAI(ctx, conn, []aiMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, effort, onDelta)
}

func StreamAIWithImage(ctx context.Context, conn aiConn, system, user, imageDataURL, effort string, onDelta func(string)) (string, error) {
	if imageDataURL == "" {
		return "", &aiFailure{kind: aiFailureBadRequest, msg: "截图内容为空，无法发送给模型。"}
	}
	content := []map[string]any{
		{"type": "text", "text": user},
		{"type": "image_url", "image_url": map[string]string{"url": imageDataURL}},
	}
	return streamAI(ctx, conn, []aiMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: content},
	}, effort, onDelta)
}

func streamAI(ctx context.Context, conn aiConn, messages []aiMessage, effort string, onDelta func(string)) (string, error) {
	model := strings.TrimSpace(conn.Model)
	if model == "" {
		return "", &aiFailure{kind: aiFailureBadRequest, msg: "请先在设置里填写模型 ID。"}
	}
	if !conn.IsMagpie() {
		effort = ""
	}
	endpoint, err := aiChatEndpoint(conn.Endpoint, conn.IsMagpie())
	if err != nil {
		return "", err
	}

	reqBody := aiChatRequest{Model: model, Stream: true, Messages: messages}
	if effort != "" && effort != "off" && effort != "none" {
		reqBody.ReasoningEffort = effort
		reqBody.Reasoning = &struct {
			Effort string `json:"effort"`
		}{Effort: effort}
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("无法编码 AI 请求：%w", err)
	}
	streamCtx, streamCancel := context.WithCancel(ctx)
	defer streamCancel()

	req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("无效的 AI 地址：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", aiUserAgent())
	aiSetAuth(req, conn.Key)

	resp, err := aiHTTPClient.Do(req)
	if err != nil {
		return "", aiTransportFailure(err, conn)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return "", aiHTTPFailure(resp.StatusCode, b, conn.Key)
	}

	var idleTimer *time.Timer
	var idleTimedOut atomic.Bool
	if aiStreamIdleTimeout > 0 {
		idleTimer = time.AfterFunc(aiStreamIdleTimeout, func() {
			idleTimedOut.Store(true)
			streamCancel()
		})
		defer idleTimer.Stop()
	}

	var sb strings.Builder
	var rawPrefix bytes.Buffer
	sawData := false
	sawDone := false
	finishReason := ""
	limited := &io.LimitedReader{R: resp.Body, N: maxAIStreamBytes}
	sc := bufio.NewScanner(limited)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if idleTimer != nil {
			idleTimer.Reset(aiStreamIdleTimeout)
		}
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			if !sawData && rawPrefix.Len() < 8<<10 {
				trimmed := strings.TrimSpace(line)
				if trimmed != "" {
					if rawPrefix.Len() > 0 {
						rawPrefix.WriteByte('\n')
					}
					rawPrefix.WriteString(trimmed)
				}
			}
			continue
		}
		sawData = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			sawDone = true
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Error   json.RawMessage `json:"error"`
			Message string          `json:"message"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if (len(chunk.Error) > 0 && string(chunk.Error) != "null") || (chunk.Message != "" && len(chunk.Choices) == 0) {
			msg := aiErrorMessage([]byte(payload))
			if msg == "" {
				msg = "服务在流式响应中返回了错误。"
			}
			return sb.String(), &aiFailure{kind: classifyStreamErrorKind(payload, msg), msg: redactAIKey(msg, conn.Key)}
		}
		if len(chunk.Choices) > 0 {
			if c := chunk.Choices[0].Delta.Content; c != "" {
				sb.WriteString(c)
				if onDelta != nil {
					onDelta(c)
				}
			}
			if fr := chunk.Choices[0].FinishReason; fr != "" {
				finishReason = fr
			}
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return sb.String(), ctx.Err()
		}
		if idleTimedOut.Load() {
			return sb.String(), &aiFailure{kind: aiFailureTimeout, msg: "模型长时间未返回新内容，已中止本次流式响应。"}
		}
		if errors.Is(err, bufio.ErrTooLong) {
			return sb.String(), &aiFailure{kind: aiFailureProtocol, msg: "服务返回的单行数据过大，无法解析。"}
		}
		if limited.N <= 0 {
			return sb.String(), &aiFailure{kind: aiFailureProtocol, msg: "服务返回的内容超过 8MB，已停止接收。"}
		}
		return sb.String(), aiTransportFailure(err, conn)
	}
	out := strings.TrimSpace(sb.String())
	if out == "" {
		if !sawData && rawPrefix.Len() > 0 {
			if msg := aiErrorMessage(rawPrefix.Bytes()); msg != "" {
				return "", &aiFailure{kind: aiFailureBadRequest, msg: redactAIKey(msg, conn.Key)}
			}
		}
		return "", &aiFailure{kind: aiFailureProtocol, msg: "服务没有返回内容。确认地址是 OpenAI 兼容接口，并检查模型是否可用。"}
	}
	complete := sawDone || finishReason != ""
	if limited.N <= 0 && !complete {
		return out, &aiFailure{kind: aiFailureProtocol, msg: "服务返回的内容超过 8MB，已停止接收。"}
	}
	return out, nil
}

func aiUserAgent() string {
	return "fastDictionary (" + runtime.GOOS + ")"
}

func classifyStreamErrorKind(payload, msg string) aiFailureKind {
	low := strings.ToLower(payload + " " + msg)
	switch {
	case strings.Contains(low, "rate_limit"), strings.Contains(low, "rate limit"), strings.Contains(low, "too many requests"), strings.Contains(low, "429"):
		return aiFailureRateLimit
	case strings.Contains(low, "overloaded"), strings.Contains(low, "server_error"), strings.Contains(low, "internal error"), strings.Contains(low, "unavailable"), strings.Contains(low, "502"), strings.Contains(low, "503"), strings.Contains(low, "504"):
		return aiFailureServer
	default:
		return aiFailureBadRequest
	}
}

func aiSetAuth(req *http.Request, key string) {
	key = normalizeAPIKey(key)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

func aiChatEndpoint(raw string, magpie bool) (string, error) {
	u, err := aiBaseURL(raw, magpie)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/chat/completions"
	u.RawPath = ""
	return u.String(), nil
}

func aiModelsEndpoint(raw string, magpie bool) (string, error) {
	u, err := aiBaseURL(raw, magpie)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/models"
	u.RawPath = ""
	u.RawQuery = ""
	return u.String(), nil
}

func aiBaseURL(raw string, magpie bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if !magpie {
			return nil, &aiFailure{kind: aiFailureBadRequest, msg: "请先填写 API 地址。"}
		}
		raw = magpieDefaultEndpoint
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return nil, &aiFailure{kind: aiFailureBadRequest, msg: "API 地址必须是有效的 http:// 或 https:// 地址，且不能包含用户名或片段。"}
	}
	if u.Scheme == "http" && !isLocalOrPrivateHost(u.Hostname()) {
		return nil, &aiFailure{kind: aiFailureBadRequest, msg: "远程 API 地址必须使用 https://（仅本机或局域网地址允许 http://）。"}
	}
	p := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/chat/completions", "/models"} {
		p = strings.TrimSuffix(p, suffix)
	}
	if p == "" {
		p = "/v1"
	}
	u.Path = p
	u.RawPath = ""
	return u, nil
}

func FetchAvailableModels(ctx context.Context, conn aiConn) ([]string, error) {
	endpoint, err := aiModelsEndpoint(conn.Endpoint, conn.IsMagpie())
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &aiFailure{kind: aiFailureBadRequest, msg: "无效的模型列表地址。"}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", aiUserAgent())
	aiSetAuth(req, conn.Key)

	resp, err := aiHTTPClient.Do(req)
	if err != nil {
		return nil, aiTransportFailure(err, conn)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes+1))
	if err != nil {
		return nil, aiTransportFailure(err, conn)
	}
	if len(body) > maxAIResponseBytes {
		return nil, &aiFailure{kind: aiFailureProtocol, msg: "服务返回的模型列表过大。"}
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errAIModelsUnsupported
	}
	if resp.StatusCode != http.StatusOK {
		return nil, aiHTTPFailure(resp.StatusCode, body, conn.Key)
	}

	var data struct {
		Data []struct {
			ID              string   `json:"id"`
			ReasoningLevels []string `json:"reasoning_levels"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, &aiFailure{kind: aiFailureProtocol, msg: "服务返回的模型列表不是 JSON。该服务可能不支持获取模型，请手动填写模型 ID。"}
	}
	levels := make(map[string][]string)
	seen := make(map[string]bool)
	var out []string
	normalizeID := func(id string) string {
		id = strings.TrimSpace(id)
		id = strings.TrimPrefix(id, "models/")
		return strings.TrimSpace(id)
	}
	add := func(id string) {
		id = normalizeID(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, m := range data.Data {
		add(m.ID)
		if len(m.ReasoningLevels) > 0 {
			if key := normalizeID(m.ID); key != "" {
				levels[key] = m.ReasoningLevels
			}
		}
	}
	for _, m := range data.Models {
		add(m.Name)
	}
	if len(out) == 0 {
		if msg := aiErrorMessage(body); msg != "" {
			return nil, &aiFailure{kind: aiFailureBadRequest, msg: redactAIKey(msg, conn.Key)}
		}
		return nil, &aiFailure{kind: aiFailureProtocol, msg: "服务没有返回可用模型，请手动填写模型 ID。"}
	}
	sort.Strings(out)
	if conn.IsMagpie() {
		modelEfforts.Lock()
		modelEfforts.m = levels
		modelEfforts.Unlock()
	}
	return out, nil
}

func aiHTTPFailure(status int, body []byte, key string) error {
	detail := aiErrorMessage(body)
	if detail != "" {
		detail = redactAIKey(detail, key)
	}
	fail := func(kind aiFailureKind, msg string) error {
		return &aiFailure{kind: kind, msg: msg}
	}
	switch status {
	case http.StatusUnauthorized:
		return fail(aiFailureAuth, "API Key 无效或已过期。请重新复制 Key，确认没有多余空格，也不要带 Bearer 前缀。")
	case http.StatusForbidden:
		return fail(aiFailurePermission, "服务拒绝访问（403）：可能没有开通该模型、余额不足，或所在地区不支持。")
	case http.StatusNotFound:
		return fail(aiFailureNotFound, "地址或模型不存在（404）。检查 API 地址是否填到 /v1，或点「获取模型」重新选择。")
	case http.StatusTooManyRequests:
		return fail(aiFailureRateLimit, "请求过于频繁或额度用完（429）。等一分钟，或到服务商控制台查看余额。")
	case http.StatusBadRequest:
		if detail != "" {
			return fail(aiFailureBadRequest, "请求被服务拒绝（400）："+detail)
		}
		return fail(aiFailureBadRequest, "请求被服务拒绝（400）。检查模型 ID、地址和参数。")
	}
	if status >= 500 {
		return fail(aiFailureServer, fmt.Sprintf("服务商暂时故障（HTTP %d），稍后重试或换一个模型。", status))
	}
	if detail != "" {
		return fail(aiFailureUnknown, fmt.Sprintf("服务返回 HTTP %d：%s", status, detail))
	}
	return fail(aiFailureUnknown, fmt.Sprintf("服务返回 HTTP %d。", status))
}

func aiTransportFailure(err error, conn aiConn) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &aiFailure{kind: aiFailureTimeout, msg: "连接超时。检查网络或代理，或换一个服务商。"}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &aiFailure{kind: aiFailureTimeout, msg: "连接超时。检查网络或代理，或换一个服务商。"}
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &aiFailure{kind: aiFailureNetwork, msg: "找不到服务地址，请检查 API 地址拼写。"}
	}
	text := strings.ToLower(err.Error())
	refused := isConnRefused(err)
	if refused && conn.IsMagpie() {
		return &aiFailure{kind: aiFailureMagpieDown, msg: "连不上本机 Magpie（127.0.0.1:3425）。没装 Magpie 的话，把「模型服务」换成 DeepSeek 等服务商，填上 API Key。"}
	}
	if refused {
		return &aiFailure{kind: aiFailureNetwork, msg: "服务拒绝连接。检查地址和端口，确认服务已经启动。"}
	}
	if strings.Contains(text, "certificate") || strings.Contains(text, "x509") {
		return &aiFailure{kind: aiFailureNetwork, msg: "TLS 证书校验失败。检查系统时间、代理或公司网络的证书设置。"}
	}
	return &aiFailure{kind: aiFailureNetwork, msg: "无法连接 AI 服务。检查地址、网络或代理设置。"}
}

func isConnRefused(err error) bool {
	const wsaeconnrefused = syscall.Errno(10061)
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeconnrefused)
}

func aiErrorMessage(body []byte) string {
	var value struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	message := value.Message
	if len(value.Error) > 0 {
		var text string
		if json.Unmarshal(value.Error, &text) == nil {
			message = text
		} else {
			var detail struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(value.Error, &detail) == nil && detail.Message != "" {
				message = detail.Message
			}
		}
	}
	message = strings.Join(strings.Fields(message), " ")
	return truncateFor(message, 240)
}

func redactAIKey(text, key string) string {
	key = normalizeAPIKey(key)
	if key != "" {
		text = strings.ReplaceAll(text, key, "[已隐藏]")
	}
	return text
}

func aiErrorDetail(err error) string {
	if err == nil {
		return ""
	}
	var f *aiFailure
	if errors.As(err, &f) {
		return f.msg
	}
	return err.Error()
}
