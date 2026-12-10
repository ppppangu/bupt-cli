package platform

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"bupt.local/cli/internal/domain"
)

// The portal advertises the data plane; RPC callers never supply an upstream URL.
func publicModelGateway(base, portal string) (*url.URL, error) {
	u, e := url.Parse(strings.TrimSuffix(base, "/"))
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.Contains(u.Path, "\\") || path.Clean(u.Path) != u.Path {
		return nil, domain.E("MODEL_GATEWAY_UNTRUSTED", "模型网关地址不符合当前配置的 HTTPS 来源。")
	}
	official := strings.EqualFold(u.Hostname(), "myai.bupt.edu.cn") || strings.EqualFold(u.Hostname(), "ai.bupt.edu.cn")
	if official {
		if u.Port() != "" && u.Port() != "443" || u.Path != "/llm-gw/v1" {
			return nil, domain.E("MODEL_GATEWAY_UNTRUSTED", "学校网关的端口或服务路径与已核验的配置不一致。")
		}
	} else {
		configured, err := url.Parse(portal)
		if err != nil || configured.Scheme != "https" || configured.User != nil || !strings.EqualFold(u.Host, configured.Host) {
			return nil, domain.E("MODEL_GATEWAY_UNTRUSTED", "网关不属于学校模型服务或当前配置可信的门户来源。")
		}
	}
	return u, nil
}

func (c *Client) trialTarget(base string, req domain.TrialRequest) (string, error) {
	u, err := publicModelGateway(base, c.profile.PortalURL)
	if err != nil {
		return "", err
	}
	switch req.Path {
	case "/chat/completions", "/embeddings", "/rerank":
	default:
		return "", domain.E("MODEL_TRIAL_UNSUPPORTED", "未知的模型试用接口。")
	}
	u.Path += req.Path
	if c.gateway != nil {
		if c.gateway.Scheme != "https" {
			return "", domain.E("MODEL_GATEWAY_UNTRUSTED", "模型请求需要 HTTPS WebVPN。")
		}
		return ProxyURL(c.gateway.String(), u.String())
	}
	return u.String(), nil
}

func (c *Client) doModelTrialHTTP(ctx context.Context, base string, trial domain.TrialRequest, secret string, stream bool) (*http.Response, string, time.Time, error) {
	c.mu.Lock()
	remaining := time.Until(c.retryTrialAfter)
	c.mu.Unlock()
	if remaining > 0 {
		return nil, "", time.Time{}, domain.E("MODEL_RATE_LIMITED", fmt.Sprintf("学校网关限流，请在 %d 秒后再发起试用。", int(remaining.Seconds())+1))
	}
	dest, e := c.trialTarget(base, trial)
	if e != nil {
		return nil, "", time.Time{}, e
	}
	if secret == "" || strings.ContainsAny(secret, "\x00\r\n") {
		return nil, "", time.Time{}, domain.E("KEY_NOT_STORED", "控制器缺少可用的密钥完整值。")
	}
	payload := maps.Clone(trial.Body)
	if stream {
		payload["stream"] = true
	}
	body, e := json.Marshal(payload)
	if e != nil {
		return nil, "", time.Time{}, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, dest, bytes.NewReader(body))
	if e != nil {
		return nil, "", time.Time{}, domain.E("MODEL_GATEWAY_UNTRUSTED", "无法构建模型请求。")
	}
	req.GetBody = nil // A lost response must never cause the credentialed POST to be replayed.
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream, application/json")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	httpc := *c.http
	httpc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if c.gateway == nil {
		httpc.Jar = nil
	} else {
		req.Header.Set("Origin", c.gateway.String())
		req.Header.Set("Referer", c.endpoint("/apikeys/guide"))
	}
	start := time.Now()
	resp, e := httpc.Do(req)
	if e != nil {
		return nil, "", start, domain.E("MODEL_RESULT_UNKNOWN", "模型网关的请求结果未知。请核对用量后再决定是否重新发送。")
	}
	gatewayID := resp.Header.Get("X-Request-Id")
	if len(gatewayID) > 256 || strings.Contains(gatewayID, secret) || strings.IndexFunc(gatewayID, unicode.IsControl) >= 0 {
		gatewayID = ""
	}
	responseError := func(code, message string) error {
		resp.Body.Close()
		return &domain.Error{Code: code, Message: message, RequestID: gatewayID}
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		if next, err := resp.Location(); c.gateway != nil && err == nil && next.Host == c.gateway.Host && strings.HasPrefix(next.Path, "/login") {
			resp.Body.Close()
			return nil, "", start, domain.E("GATEWAY_AUTH_EXPIRED", "WebVPN 已过期，请运行 bupt login。")
		}
		resp.Body.Close()
		return nil, "", start, domain.E("MODEL_GATEWAY_REDIRECT", "模型网关要求重定向；本次请求已结束。")
	case resp.StatusCode == 401:
		resp.Body.Close()
		return nil, "", start, domain.E("MODEL_KEY_REJECTED", "模型网关未接受所选 Key，请检查启用状态。")
	case resp.StatusCode == 402:
		return nil, "", start, responseError("MODEL_BALANCE_INSUFFICIENT", "学校网关拒绝调用，余额或可用额度不足。")
	case resp.StatusCode == 403:
		resp.Body.Close()
		return nil, "", start, domain.E("MODEL_ACCESS_DENIED", "模型网关拒绝本次调用，请检查 Key 范围和账户额度。")
	case resp.StatusCode == 429:
		c.mu.Lock()
		c.retryTrialAfter = time.Now().Add(retryDelay(resp.Header.Get("Retry-After")))
		c.mu.Unlock()
		resp.Body.Close()
		return nil, "", start, domain.E("MODEL_RATE_LIMITED", "模型网关限流或当前额度不足，请查看余额和用量。")
	case resp.StatusCode == 404:
		resp.Body.Close()
		return nil, "", start, domain.E("MODEL_ENDPOINT_UNAVAILABLE", "网关未提供所选模型或该类型的调用接口。")
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, "", start, responseError("MODEL_GATEWAY_ERROR", "模型网关未完成调用（"+http.StatusText(resp.StatusCode)+"）。")
	}
	return resp, gatewayID, start, nil
}

func (c *Client) RunModelTrial(ctx context.Context, base string, trial domain.TrialRequest, secret string) (domain.TrialResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	resp, gatewayID, start, e := c.doModelTrialHTTP(ctx, base, trial, secret, false)
	if e != nil {
		return domain.TrialResult{}, e
	}
	defer resp.Body.Close()
	return readJSONTrialResponse(trial, resp.Body, secret, gatewayID, start)
}

func (c *Client) StreamModelTrial(ctx context.Context, base string, trial domain.TrialRequest, secret string, onDelta func(domain.TrialDelta) error) (domain.TrialResult, error) {
	if trial.Kind != "chat" {
		res, err := c.RunModelTrial(ctx, base, trial, secret)
		if err == nil && onDelta != nil && res.Answer != "" {
			_ = onDelta(domain.TrialDelta{Text: res.Answer, Finish: res.Finish})
		}
		return res, err
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	resp, gatewayID, start, e := c.doModelTrialHTTP(ctx, base, trial, secret, true)
	if e != nil {
		return domain.TrialResult{}, e
	}
	defer resp.Body.Close()
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	reader := bufio.NewReaderSize(resp.Body, 16*1024)
	isSSE := strings.Contains(ct, "text/event-stream")
	if !isSSE {
		if peek, _ := reader.Peek(64); len(peek) > 0 {
			trimmed := bytes.TrimSpace(peek)
			if bytes.HasPrefix(trimmed, []byte("data:")) || bytes.HasPrefix(trimmed, []byte("event:")) || bytes.HasPrefix(trimmed, []byte(":")) {
				isSSE = true
			}
		}
	}
	if !isSSE {
		res, err := readJSONTrialResponse(trial, reader, secret, gatewayID, start)
		if err == nil && onDelta != nil && (res.Answer != "" || res.Reasoning != "") {
			if cbErr := onDelta(domain.TrialDelta{Text: res.Answer, Reasoning: res.Reasoning, Finish: res.Finish}); cbErr != nil {
				return res, cbErr
			}
		}
		return res, err
	}
	return readSSETrialResponse(trial, reader, secret, gatewayID, start, onDelta)
}

func readJSONTrialResponse(trial domain.TrialRequest, body io.Reader, secret, gatewayID string, start time.Time) (domain.TrialResult, error) {
	responseError := func(code, message string) error {
		return &domain.Error{Code: code, Message: message, RequestID: gatewayID}
	}
	const limit = 4 << 20
	raw, e := io.ReadAll(io.LimitReader(body, limit+1))
	if e != nil {
		return domain.TrialResult{}, responseError("MODEL_RESULT_UNKNOWN", "未收到完整模型结果，请核对用量后再决定是否重发。")
	}
	if len(raw) > limit {
		return domain.TrialResult{}, responseError("MODEL_RESPONSE_LARGE", "试用响应超出 4 MiB 显示上限。")
	}
	if bytes.Contains(raw, []byte(secret)) {
		return domain.TrialResult{}, responseError("MODEL_PROTOCOL", "网关响应包含认证材料，无法显示。")
	}
	result, e := parseTrialResponse(trial, raw)
	if e != nil {
		return domain.TrialResult{}, responseError("MODEL_PROTOCOL", e.Error())
	}
	result.RequestID = gatewayID
	result.ElapsedMS = time.Since(start).Milliseconds()
	return result, nil
}

func readSSETrialResponse(trial domain.TrialRequest, body io.Reader, secret, gatewayID string, start time.Time, onDelta func(domain.TrialDelta) error) (domain.TrialResult, error) {
	responseError := func(code, message string) error {
		return &domain.Error{Code: code, Message: message, RequestID: gatewayID}
	}
	const limit = 4 << 20
	res := domain.TrialResult{Kind: trial.Kind, Model: trial.Model, RequestID: gatewayID}
	reader, ok := body.(*bufio.Reader)
	if !ok {
		reader = bufio.NewReaderSize(body, 16*1024)
	}
	var answer, reasoning strings.Builder
	var totalBytes int
	var secretBytes = []byte(secret)
	sawChunk := false

	type choicePayload struct {
		Content          json.RawMessage `json:"content"`
		ReasoningContent json.RawMessage `json:"reasoning_content"`
		Reasoning        json.RawMessage `json:"reasoning"`
		Refusal          string          `json:"refusal"`
	}

	for {
		line, err := reader.ReadBytes('\n')
		totalBytes += len(line)
		if totalBytes > limit {
			return domain.TrialResult{}, responseError("MODEL_RESPONSE_LARGE", "流式响应超出 4 MiB 显示上限。")
		}
		if len(secretBytes) > 0 && bytes.Contains(line, secretBytes) {
			return domain.TrialResult{}, responseError("MODEL_PROTOCOL", "网关响应包含认证材料，无法显示。")
		}
		trimmed := strings.TrimSpace(string(line))
		if strings.HasPrefix(trimmed, "data:") {
			payload := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
			if payload == "[DONE]" {
				break
			}
			if payload != "" {
				var doc struct {
					ID         string             `json:"id"`
					CostPoints *float64           `json:"cost_points"`
					Error      json.RawMessage    `json:"error"`
					Usage      *domain.TrialUsage `json:"usage"`
					Choices    []struct {
						Finish  string         `json:"finish_reason"`
						Delta   *choicePayload `json:"delta"`
						Message *choicePayload `json:"message"`
					} `json:"choices"`
				}
				if json.Unmarshal([]byte(payload), &doc) != nil || len(doc.Error) > 0 && string(doc.Error) != "null" {
					return domain.TrialResult{}, responseError("MODEL_PROTOCOL", "网关返回的流式数据与对话格式不符。")
				}
				sawChunk = true
				if doc.ID != "" && len(doc.ID) <= 256 && strings.IndexFunc(doc.ID, unicode.IsControl) < 0 {
					res.ResponseID = doc.ID
				}
				if doc.Usage != nil {
					res.Usage = doc.Usage
				}
				if doc.CostPoints != nil && *doc.CostPoints >= 0 {
					res.CostPoints = doc.CostPoints
				}
				if len(doc.Choices) > 0 {
					first := doc.Choices[0]
					if first.Finish != "" {
						res.Finish = first.Finish
					}
					part := first.Delta
					if part == nil {
						part = first.Message
					}
					var deltaText, deltaReasoning string
					if part != nil {
						deltaText, deltaReasoning = extractContentAndReasoning(part.Content)
						if deltaText == "" {
							deltaText = part.Refusal
						}
						if rc := extractContentText(part.ReasoningContent); rc != "" {
							deltaReasoning += rc
						} else if r := extractContentText(part.Reasoning); r != "" {
							deltaReasoning += r
						}
					}
					if deltaText != "" {
						answer.WriteString(deltaText)
					}
					if deltaReasoning != "" {
						reasoning.WriteString(deltaReasoning)
					}
					if onDelta != nil && (deltaText != "" || deltaReasoning != "" || first.Finish != "") {
						if cbErr := onDelta(domain.TrialDelta{Text: deltaText, Reasoning: deltaReasoning, Finish: first.Finish}); cbErr != nil {
							res.Answer = answer.String()
							res.Reasoning = reasoning.String()
							res.ElapsedMS = time.Since(start).Milliseconds()
							return res, cbErr
						}
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			res.Answer = answer.String()
			res.Reasoning = reasoning.String()
			res.ElapsedMS = time.Since(start).Milliseconds()
			return res, responseError("MODEL_RESULT_UNKNOWN", "流式连接中途断开，结果未完整接收。请核对用量后再决定是否重发。")
		}
	}
	res.Answer = answer.String()
	res.Reasoning = reasoning.String()
	res.ElapsedMS = time.Since(start).Milliseconds()
	if !sawChunk {
		return domain.TrialResult{}, responseError("MODEL_PROTOCOL", "网关未返回有效的流式内容。")
	}
	if res.Answer == "" && res.Reasoning == "" && res.Finish != "length" && res.Finish != "content_filter" {
		return domain.TrialResult{}, responseError("MODEL_PROTOCOL", "网关流式回复为空。")
	}
	return res, nil
}

func extractContentText(raw json.RawMessage) string {
	text, _ := extractContentAndReasoning(raw)
	return text
}

func extractContentAndReasoning(raw json.RawMessage) (string, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, ""
	}
	var blocks []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Thinking string `json:"thinking"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var ans, think strings.Builder
		for _, part := range blocks {
			switch part.Type {
			case "text", "output_text":
				ans.WriteString(part.Text)
			case "thinking", "reasoning":
				if part.Thinking != "" {
					think.WriteString(part.Thinking)
				} else {
					think.WriteString(part.Text)
				}
			}
		}
		return ans.String(), think.String()
	}
	return "", ""
}
func parseTrialResponse(req domain.TrialRequest, b []byte) (domain.TrialResult, error) {
	res := domain.TrialResult{Kind: req.Kind, Model: req.Model}
	invalid := domain.E("MODEL_PROTOCOL", "网关返回的结果与所选模型的接口格式不符。")
	var doc struct {
		ID         string
		CostPoints *float64 `json:"cost_points"`
		Error      json.RawMessage
		Usage      *domain.TrialUsage
		Choices    []struct {
			Finish  string `json:"finish_reason"`
			Message *struct {
				Content          json.RawMessage `json:"content"`
				ReasoningContent json.RawMessage `json:"reasoning_content"`
				Reasoning        json.RawMessage `json:"reasoning"`
				Refusal          string          `json:"refusal"`
			}
		}
		Data []struct {
			Index     *int
			Embedding []float64
		}
		Results []struct {
			Index *int
			Score *float64 `json:"relevance_score"`
		}
	}
	if e := json.Unmarshal(b, &doc); e != nil || len(doc.Error) > 0 && string(doc.Error) != "null" {
		return res, invalid
	}
	res.Usage = doc.Usage
	if len(doc.ID) <= 256 && strings.IndexFunc(doc.ID, unicode.IsControl) < 0 {
		res.ResponseID = doc.ID
	}
	if doc.CostPoints != nil && *doc.CostPoints >= 0 {
		res.CostPoints = doc.CostPoints
	}
	switch req.Kind {
	case "chat":
		if len(doc.Choices) == 0 || doc.Choices[0].Message == nil {
			return res, invalid
		}
		first := doc.Choices[0]
		res.Finish = first.Finish
		raw := first.Message.Content
		if len(raw) > 0 && string(raw) != "null" {
			var text string
			if json.Unmarshal(raw, &text) == nil {
				res.Answer = text
			} else {
				var blocks []struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					Thinking string `json:"thinking"`
				}
				if json.Unmarshal(raw, &blocks) != nil {
					return res, invalid
				}
				for _, part := range blocks {
					switch part.Type {
					case "text", "output_text":
						res.Answer += part.Text
					case "thinking", "reasoning":
						if part.Thinking != "" {
							res.Reasoning += part.Thinking
						} else {
							res.Reasoning += part.Text
						}
					}
				}
			}
		}
		if rc := extractContentText(first.Message.ReasoningContent); rc != "" {
			res.Reasoning += rc
		} else if r := extractContentText(first.Message.Reasoning); r != "" {
			res.Reasoning += r
		}
		if res.Answer == "" {
			res.Answer = first.Message.Refusal
		}
		if res.Answer == "" && res.Reasoning == "" && res.Finish != "length" && res.Finish != "content_filter" {
			return res, invalid
		}
	case "embedding":
		texts, _ := req.Body["input"].([]string)
		if len(texts) == 0 || len(doc.Data) != len(texts) {
			return res, invalid
		}
		res.Vectors = make([][]float64, len(texts))
		dim := len(doc.Data[0].Embedding)
		for _, row := range doc.Data {
			if dim == 0 || len(row.Embedding) != dim || row.Index == nil || *row.Index < 0 || *row.Index >= len(texts) || res.Vectors[*row.Index] != nil {
				return res, invalid
			}
			res.Vectors[*row.Index] = row.Embedding
		}
	case "rerank":
		docs, _ := req.Body["documents"].([]string)
		n, _ := req.Body["top_n"].(int)
		if len(doc.Results) == 0 || len(doc.Results) > n {
			return res, invalid
		}
		used := make(map[int]bool, len(doc.Results))
		for _, item := range doc.Results {
			if item.Index == nil || *item.Index < 0 || *item.Index >= len(docs) || item.Score == nil || used[*item.Index] {
				return res, invalid
			}
			used[*item.Index] = true
			res.Ranked = append(res.Ranked, domain.RankedText{Index: *item.Index, Score: *item.Score, Text: docs[*item.Index]})
		}
	default:
		return res, invalid
	}
	return res, nil
}
