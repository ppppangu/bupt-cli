package platform

import (
	"bupt.local/cli/internal/domain"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestModelGatewayDistinguishesBalanceRejectionAndLostResponse(t *testing.T) {
	for _, scenario := range []struct {
		name, code string
	}{
		{"balance", "MODEL_BALANCE_INSUFFICIENT"},
		{"lost-response", "MODEL_RESULT_UNKNOWN"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var requests atomic.Int32
			upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				body, _ := io.ReadAll(r.Body)
				if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || !strings.Contains(string(body), "billable-input") {
					t.Error("unexpected model request")
				}
				if scenario.name == "balance" {
					w.Header().Set("X-Request-Id", "billing-402")
					w.WriteHeader(http.StatusPaymentRequired)
				} else {
					<-r.Context().Done() // the gateway received a POST but the client gets no reply
				}
			}))
			defer upstream.Close()
			c, err := New(domain.Profile{Name: "fixture", PlatformURL: upstream.URL, PortalURL: upstream.URL}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			c.http.Transport = upstream.Client().Transport
			req, err := (domain.PortalModel{ID: "m", Kind: "chat"}).TrialRequest(domain.TrialInput{Texts: []string{"billable-input"}})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			got, err := c.RunModelTrial(ctx, upstream.URL+"/v1", req, "fixture-key")
			assertCode(t, err, scenario.code)
			if got.CostPoints != nil || requests.Load() != 1 {
				t.Fatal(got, requests.Load())
			}
		})
	}
}

func TestModelGatewayPostsOnlyTheEditedRequestAndParsesEachType(t *testing.T) {
	const secret = "fixture-secret-never-display"
	for _, tc := range []struct {
		kind, text, reply string
		in                domain.TrialInput
	}{
		{"chat", "我输入的课题", `{"id":"reply-42","cost_points":0,"choices":[{"finish_reason":"stop","message":{"content":"模型的回复"}}],"usage":{"prompt_tokens":8,"completion_tokens":3,"total_tokens":11}}`, domain.TrialInput{Texts: []string{"我输入的课题"}}},
		{"embedding", "向量文本", `{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]}]}`, domain.TrialInput{Texts: []string{"向量文本", "另一段"}}},
		{"rerank", "想借书", `{"results":[{"index":1,"relevance_score":0.94},{"index":0,"relevance_score":0.1}]}`, domain.TrialInput{Query: "想借书", Documents: []string{"食堂", "图书馆"}}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			m := domain.PortalModel{ID: "current-id", Kind: tc.kind}
			req, e := m.TrialRequest(tc.in)
			if e != nil {
				t.Fatal(e)
			}
			calls := 0
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				b, _ := io.ReadAll(r.Body)
				if r.Method != "POST" || r.URL.Path != "/v1"+req.Path || r.Header.Get("Authorization") != "Bearer "+secret || !strings.Contains(string(b), tc.text) || strings.Contains(string(b), secret) || r.Header.Get("Cookie") != "" {
					t.Error("unexpected inference request")
				}
				w.Header().Set("X-Request-Id", "gateway-call-7")
				fmt.Fprint(w, tc.reply)
			}))
			defer s.Close()
			c, _ := New(domain.Profile{Name: "f", PlatformURL: s.URL, PortalURL: s.URL}, &memoryVault{})
			defer c.Close()
			c.http.Transport = s.Client().Transport
			url, _ := url.Parse(s.URL)
			c.cookies.SetCookies(url, []*http.Cookie{{Name: "portal", Value: "management-cookie", Path: "/"}})
			r, e := c.RunModelTrial(t.Context(), s.URL+"/v1", req, secret)
			if e != nil || calls != 1 || r.Kind != tc.kind || r.Model != m.ID || r.RequestID != "gateway-call-7" {
				t.Fatal(r, e, calls)
			}
			switch tc.kind {
			case "chat":
				if r.ResponseID != "reply-42" || r.CostPoints == nil || *r.CostPoints != 0 || r.Answer != "模型的回复" || r.Usage == nil || *r.Usage.Total != 11 {
					t.Fatal(r)
				}
			case "embedding":
				if r.Vectors[0][0] != 1 || !strings.Contains(r.Summary(), "余弦相似度  0.0000") {
					t.Fatal(r)
				}
			case "rerank":
				if r.Ranked[0].Text != "图书馆" || r.Ranked[0].Index != 1 {
					t.Fatal(r)
				}
			}
		})
	}
}
func TestTrialRejectsRedirectsAndForeignDestinations(t *testing.T) {
	calls := 0
	const secret = "private-fixture-token"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Redirect(w, r, "/other", 307) }))
	defer s.Close()
	c, _ := New(domain.Profile{Name: "f", PlatformURL: s.URL, PortalURL: s.URL}, nil)
	defer c.Close()
	c.http.Transport = s.Client().Transport
	req, _ := (domain.PortalModel{ID: "m", Kind: "chat"}).TrialRequest(domain.TrialInput{Texts: []string{"hi"}})
	for _, base := range []string{"http://myai.bupt.edu.cn/llm-gw/v1", "https://unrelated.example/v1", "https://myai.bupt.edu.cn/untrusted", "https://myai.bupt.edu.cn/llm-gw/v1?q=1", "https://user@myai.bupt.edu.cn/llm-gw/v1"} {
		_, e := c.RunModelTrial(t.Context(), base, req, secret)
		assertCode(t, e, "MODEL_GATEWAY_UNTRUSTED")
	}
	_, e := c.RunModelTrial(t.Context(), s.URL+"/v1", req, secret)
	assertCode(t, e, "MODEL_GATEWAY_REDIRECT")
	if calls != 1 || strings.Contains(e.Error(), secret) {
		t.Fatal("replayed redirect or leaked secret", calls)
	}
}
func TestTrialRoutesBearerThroughSelectedWebVPN(t *testing.T) {
	c, _ := New(domain.Profile{Name: "p", GatewayURL: "https://webvpn.bupt.edu.cn", PlatformURL: "https://gpuhub.bupt.edu.cn"}, nil)
	defer c.Close()
	c.cookies.SetCookies(c.gateway, []*http.Cookie{{Name: "vpn", Value: "fixture", Path: "/"}})
	dest, _ := ProxyURL(c.gateway.String(), "https://myai.bupt.edu.cn/llm-gw/v1/embeddings")
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != dest || !strings.Contains(r.Header.Get("Cookie"), "vpn=fixture") || r.Header.Get("Authorization") != "Bearer fixture-trial-secret" {
			t.Fatal("wrong transport or credential")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"index":0,"embedding":[1]}]}`)), Header: http.Header{}, Request: r}, nil
	})
	req, _ := (domain.PortalModel{ID: "m", Kind: "embedding"}).TrialRequest(domain.TrialInput{Texts: []string{"x"}})
	if _, e := c.RunModelTrial(context.Background(), "https://myai.bupt.edu.cn/llm-gw/v1", req, "fixture-trial-secret"); e != nil {
		t.Fatal(e)
	}
}
func TestTrialRejectsMalformedResults(t *testing.T) {
	req, _ := (domain.PortalModel{ID: "m", Kind: "rerank"}).TrialRequest(domain.TrialInput{Query: "q", Documents: []string{"a"}})
	for _, doc := range []string{`{"results":[{"index":9,"relevance_score":1}]}`, `{"results":[{"index":0}]}`, `{"error":{"message":"upstream error"}}`} {
		if !json.Valid([]byte(doc)) {
			t.Fatal("bad fixture")
		}
		_, e := parseTrialResponse(req, []byte(doc))
		assertCode(t, e, "MODEL_PROTOCOL")
	}
}

func TestModelRateLimitDoesNotResend(t *testing.T) {
	n := 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Retry-After", "15")
		w.WriteHeader(429)
	}))
	defer s.Close()
	c, _ := New(domain.Profile{Name: "f", PlatformURL: s.URL, PortalURL: s.URL}, nil)
	defer c.Close()
	c.http.Transport = s.Client().Transport
	req, _ := (domain.PortalModel{ID: "m", Kind: "chat"}).TrialRequest(domain.TrialInput{Texts: []string{"test"}})
	for range 2 {
		_, e := c.RunModelTrial(t.Context(), s.URL+"/v1", req, "fixture-secret")
		assertCode(t, e, "MODEL_RATE_LIMITED")
	}
	if n != 1 {
		t.Fatal("ignored inference cooldown", n)
	}
}

func TestReadSSETrialResponseStreamingUsageAndSafety(t *testing.T) {
	req := domain.TrialRequest{Model: "qwen3.8-27b", Kind: "chat", Path: "/chat/completions"}
	sse := strings.Join([]string{
		": keepalive",
		`data: {"id":"resp-1","choices":[{"delta":{"content":"你好，"},"finish_reason":null}]}`,
		`data: {"id":"resp-1","choices":[{"delta":{"content":"北邮！"},"finish_reason":"stop"}]}`,
		`data: {"id":"resp-1","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15},"cost_points":0.000014}`,
		`data: [DONE]`,
		"",
	}, "\n")
	var deltas []string
	res, err := readSSETrialResponse(req, strings.NewReader(sse), "top-secret-key", "gw-1", time.Now(), func(d domain.TrialDelta) error {
		if d.Text != "" {
			deltas = append(deltas, d.Text)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "你好，北邮！" || strings.Join(deltas, "|") != "你好，|北邮！" {
		t.Fatalf("unexpected answer=%q deltas=%v", res.Answer, deltas)
	}
	if res.Finish != "stop" || res.ResponseID != "resp-1" || res.RequestID != "gw-1" {
		t.Fatalf("unexpected metadata: %+v", res)
	}
	if res.Usage == nil || res.Usage.Total == nil || *res.Usage.Total != 15 || res.CostPoints == nil || *res.CostPoints != 0.000014 {
		t.Fatalf("unexpected usage/cost: %+v", res)
	}

	// Secret echo must be rejected immediately.
	leak := `data: {"choices":[{"delta":{"content":"echo top-secret-key"}}]}` + "\n"
	_, err = readSSETrialResponse(req, strings.NewReader(leak), "top-secret-key", "gw-2", time.Now(), nil)
	assertCode(t, err, "MODEL_PROTOCOL")

	// Mid-stream I/O error returns MODEL_RESULT_UNKNOWN while keeping partial answer.
	broken := io.MultiReader(strings.NewReader(`data: {"choices":[{"delta":{"content":"一半"}}]}`+"\n"), failingReader{})
	partial, err := readSSETrialResponse(req, broken, "top-secret-key", "gw-3", time.Now(), nil)
	assertCode(t, err, "MODEL_RESULT_UNKNOWN")
	if partial.Answer != "一半" {
		t.Fatalf("lost partial answer: %q", partial.Answer)
	}

	// Reasoning models emitting delta.reasoning_content + delta.content stream both cleanly.
	reasoningSSE := strings.Join([]string{
		`data: {"id":"resp-r1","choices":[{"delta":{"reasoning_content":"先分析问题。","content":null},"finish_reason":null}]}`,
		`data: {"id":"resp-r1","choices":[{"delta":{"content":"答案如下。"},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
		"",
	}, "\n")
	var gotThink, gotAns strings.Builder
	rRes, err := readSSETrialResponse(req, strings.NewReader(reasoningSSE), "top-secret-key", "gw-4", time.Now(), func(d domain.TrialDelta) error {
		gotThink.WriteString(d.Reasoning)
		gotAns.WriteString(d.Text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if rRes.Reasoning != "先分析问题。" || rRes.Answer != "答案如下。" || gotThink.String() != "先分析问题。" || gotAns.String() != "答案如下。" {
		t.Fatalf("reasoning stream mismatch: res=%+v think=%q ans=%q", rRes, gotThink.String(), gotAns.String())
	}

	// Non-streaming JSON response with message.reasoning_content is also preserved.
	nonStream, err := parseTrialResponse(req, []byte(`{"choices":[{"finish_reason":"length","message":{"reasoning_content":"思考片段","content":""}}]}`))
	if err != nil || nonStream.Reasoning != "思考片段" || nonStream.Finish != "length" {
		t.Fatalf("non-stream reasoning mismatch: res=%+v err=%v", nonStream, err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
