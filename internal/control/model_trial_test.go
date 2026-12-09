package control

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/wire"
)

type trialPortal struct {
	testPortal
	key       domain.PortalKey
	calls     int
	lostReply bool
}

func (b *trialPortal) PortalPage(_ context.Context, a domain.PortalAccount, q domain.PortalInput) (domain.PortalPage, error) {
	p := domain.PortalPage{Section: q.Section, Source: "live", ObservedAt: time.Now(), Account: &a}
	switch q.Section {
	case "model":
		p.Models = []domain.PortalModel{{ID: "model-x", Kind: "chat"}}
	case "key":
		p.Keys = []domain.PortalKey{b.key}
	case "guide":
		p.Data = map[string]any{"base_url": "https://myai.bupt.edu.cn/llm-gw/v1"}
	}
	return p, nil
}
func (b *trialPortal) RunModelTrial(_ context.Context, base string, r domain.TrialRequest, secret string) (domain.TrialResult, error) {
	if base != "https://myai.bupt.edu.cn/llm-gw/v1" || r.Model != "model-x" || secret != "fixture-vault-secret" {
		return domain.TrialResult{}, domain.E("FIXTURE", "wrong decision")
	}
	b.calls++
	if b.lostReply {
		return domain.TrialResult{}, domain.E("MODEL_RESULT_UNKNOWN", "fixture consumed the request and dropped the response")
	}
	return domain.TrialResult{Model: r.Model, Kind: r.Kind, Answer: "mock-output"}, nil
}
func TestTrialChecksOwnerCurrentKeyAndScopeAndDoesNotReplay(t *testing.T) {
	c, _ := coreController(t)
	b := &trialPortal{key: domain.PortalKey{ID: "k1", Status: "active", Models: []string{"model-x"}}}
	c.opts.Factory = func(domain.Profile, domain.SecretStore) (domain.PlatformAPI, error) { return b, nil }
	ns := c.portalNamespace("bupt")
	if e := c.Vault.Put(portalCacheKey(ns, "campus-001", "secret/k1"), "fixture-vault-secret"); e != nil {
		t.Fatal(e)
	}
	rpc := domain.RPCRequest{Profile: "bupt", Method: "portal.trial"}
	p := params(map[string]any{"model": "model-x", "key_id": "k1", "idempotency_key": "attempt-1", "input": domain.TrialInput{Texts: []string{"my original text"}}})
	p.Set("dry_run", true)
	if _, e := c.Handle(t.Context(), rpc, p); e != nil || b.calls != 0 {
		t.Fatal("dry run submitted", e)
	}
	delete(p, "dry_run")
	if e := c.Store.Put("clients", "peer", ClientIdentity{ID: "peer", Profiles: []string{"bupt"}}); e != nil {
		t.Fatal(e)
	}
	rpc.ClientID = "peer"
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "OWNER_REQUIRED" || b.calls != 0 {
		t.Fatal("non-owner spent school credit", e)
	}
	rpc.ClientID = ""
	if _, e := c.Handle(t.Context(), rpc, p); e != nil || b.calls != 1 {
		t.Fatal("send failed", e)
	}
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "TRIAL_ALREADY_SUBMITTED" || b.calls != 1 {
		t.Fatal("replayed", e)
	}
	p.Set("input", domain.TrialInput{Texts: []string{"different"}})
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(e)
	}
	p.Set("idempotency_key", "attempt-2")
	b.key.Status = "disabled"
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "MODEL_KEY_SCOPE" {
		t.Fatal(e)
	}
	b.key.Status = "active"
	b.key.Models = []string{"other"}
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "MODEL_KEY_SCOPE" {
		t.Fatal(e)
	}
	b.key.Models = []string{"model-x"}
	_ = c.Vault.Delete(portalCacheKey(ns, "campus-001", "secret/k1"))
	if _, e := c.Handle(t.Context(), rpc, p); managedCode(e) != "KEY_NOT_STORED" || b.calls != 1 {
		t.Fatal(e, b.calls)
	}
	for _, v := range c.Vault.(*coreVault).values {
		if strings.Contains(string(v), "my original text") || strings.Contains(string(v), "mock-output") {
			t.Fatal("trial transcript persisted")
		}
	}
}

func TestModelUnknownEffectRequiresReconciliationAcrossControllerRestart(t *testing.T) {
	c, _ := coreController(t)
	p := &trialPortal{key: domain.PortalKey{ID: "k1", Status: "active", Models: []string{"model-x"}}, lostReply: true}
	c.opts.Factory = func(domain.Profile, domain.SecretStore) (domain.PlatformAPI, error) { return p, nil }
	ns := c.portalNamespace("bupt")
	if err := c.Vault.Put(portalCacheKey(ns, "campus-001", "secret/k1"), "fixture-vault-secret"); err != nil {
		t.Fatal(err)
	}
	request := domain.ModelInvocation{Model: "model-x", KeyID: "k1", Input: domain.TrialInput{Texts: []string{"charged once"}}, IdempotencyKey: "first"}
	rpc := domain.RPCRequest{Profile: "bupt", Method: "portal.trial"}
	run := func(c *Controller) (any, error) {
		p, err := Decode(domain.Result(request))
		if err != nil {
			t.Fatal(err)
		}
		return c.Handle(t.Context(), rpc, p)
	}
	if _, err := run(c); managedCode(err) != "MODEL_RESULT_UNKNOWN" || p.calls != 1 {
		t.Fatal(err, p.calls)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := New(c.opts)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	request.IdempotencyKey = "second"
	if _, err := run(next); managedCode(err) != "MODEL_RECONCILIATION_REQUIRED" || p.calls != 1 {
		t.Fatal(err, p.calls)
	}
	p.lostReply = false
	request.ResendAfter = "first"
	out, err := run(next)
	if err != nil || out.(domain.TrialResult).Answer != "mock-output" || p.calls != 2 {
		t.Fatal(out, err, p.calls)
	}
	if _, err := run(next); managedCode(err) != "TRIAL_ALREADY_SUBMITTED" || p.calls != 2 {
		t.Fatal(err, p.calls)
	}
	request.IdempotencyKey, request.ResendAfter = "third", ""
	if _, err := run(next); err != nil || p.calls != 3 {
		t.Fatal(err, p.calls)
	}
}

type streamingTrialPortal struct {
	*trialPortal
	chunks []string
}

func (b *streamingTrialPortal) StreamModelTrial(_ context.Context, base string, r domain.TrialRequest, secret string, onDelta func(domain.TrialDelta) error) (domain.TrialResult, error) {
	if base != "https://myai.bupt.edu.cn/llm-gw/v1" || r.Model != "model-x" || secret != "fixture-vault-secret" {
		return domain.TrialResult{}, domain.E("FIXTURE", "wrong decision")
	}
	b.calls++
	var full strings.Builder
	for _, chunk := range b.chunks {
		if err := onDelta(domain.TrialDelta{Text: chunk}); err != nil {
			return domain.TrialResult{}, err
		}
		full.WriteString(chunk)
	}
	if b.lostReply {
		return domain.TrialResult{}, domain.E("MODEL_RESULT_UNKNOWN", "stream cut mid-flight")
	}
	return domain.TrialResult{Model: r.Model, Kind: r.Kind, Answer: full.String(), Finish: "stop"}, nil
}

func runModelStreamRPC(t *testing.T, c *Controller, req domain.RPCRequest) (domain.RPCResponse, []domain.TrialDelta, *domain.TrialResult, *domain.Error) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer serverConn.Close()
		c.serveConnection(t.Context(), serverConn)
	}()
	defer func() {
		_ = clientConn.Close()
		<-done
	}()
	if err := wire.WriteJSON(clientConn, req); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(clientConn)
	var ack domain.RPCResponse
	if err := wire.ReadJSON(reader, &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Error != nil {
		return ack, nil, nil, nil
	}
	var deltas []domain.TrialDelta
	var finalResult *domain.TrialResult
	var streamErr *domain.Error
	for {
		kind, payload, err := wire.ReadFrame(reader)
		if err != nil {
			t.Fatalf("read frame: %v", err)
		}
		switch kind {
		case wire.Output:
			for _, line := range strings.Split(strings.TrimSpace(string(payload)), "\n") {
				if line == "" {
					continue
				}
				var delta domain.TrialDelta
				if err := json.Unmarshal([]byte(line), &delta); err != nil {
					t.Fatalf("delta unmarshal: %v", err)
				}
				deltas = append(deltas, delta)
			}
		case wire.Progress:
			var env struct {
				Result *domain.TrialResult `json:"result"`
			}
			if err := json.Unmarshal(payload, &env); err == nil && env.Result != nil {
				finalResult = env.Result
			}
		case wire.Failure:
			var e domain.Error
			if err := json.Unmarshal(payload, &e); err == nil {
				streamErr = &e
			}
		case wire.Exit:
			return ack, deltas, finalResult, streamErr
		}
	}
}

func TestModelTrialStreamEnforcesOwnerEmitsDeltasAndReconciles(t *testing.T) {
	c, _ := coreController(t)
	base := &trialPortal{key: domain.PortalKey{ID: "k1", Status: "active", Models: []string{"model-x"}}}
	portal := &streamingTrialPortal{trialPortal: base, chunks: []string{"hello ", "bupt"}}
	c.opts.Factory = func(domain.Profile, domain.SecretStore) (domain.PlatformAPI, error) { return portal, nil }
	ns := c.portalNamespace("bupt")
	if err := c.Vault.Put(portalCacheKey(ns, "campus-001", "secret/k1"), "fixture-vault-secret"); err != nil {
		t.Fatal(err)
	}
	if err := c.Store.Put("clients", "peer", ClientIdentity{ID: "peer", Profiles: []string{"bupt"}}); err != nil {
		t.Fatal(err)
	}

	makeReq := func(clientID string, body map[string]any) domain.RPCRequest {
		return domain.RPCRequest{
			ID:       "r1",
			ClientID: clientID,
			Profile:  "bupt",
			Method:   "portal.trial.stream",
			Params:   domain.Result(body),
		}
	}
	input := domain.TrialInput{
		Messages: []domain.ChatMessage{
			{Role: "user", Content: "hi"},
			{Role: "assistant", Content: "welcome"},
			{Role: "user", Content: "say hello"},
		},
	}

	// Non-owner must be blocked at authorization before touching the gateway.
	ack, _, _, _ := runModelStreamRPC(t, c, makeReq("peer", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-1", "input": input,
	}))
	if ack.Error == nil || ack.Error.Code != "OWNER_REQUIRED" || portal.calls != 0 {
		t.Fatalf("non-owner allowed: ack=%+v calls=%d", ack, portal.calls)
	}

	// dry_run must be rejected without calling the gateway.
	ack, _, _, _ = runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-1", "input": input, "dry_run": true,
	}))
	if ack.Error == nil || ack.Error.Code != "TRIAL_PREVIEW" || portal.calls != 0 {
		t.Fatalf("dry_run unexpected: ack=%+v calls=%d", ack, portal.calls)
	}

	// Streaming call emits delta frames + final TrialResult frame + clean exit.
	ack, deltas, finalRes, streamErr := runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-1", "input": input,
	}))
	if ack.Error != nil || streamErr != nil || portal.calls != 1 {
		t.Fatalf("stream failed: ack=%+v err=%+v calls=%d", ack, streamErr, portal.calls)
	}
	if len(deltas) != 2 || deltas[0].Text != "hello " || deltas[1].Text != "bupt" {
		t.Fatalf("unexpected deltas: %+v", deltas)
	}
	if finalRes == nil || finalRes.Answer != "hello bupt" || finalRes.Finish != "stop" {
		t.Fatalf("unexpected final result: %+v", finalRes)
	}

	// Duplicate idempotency key is rejected without re-invoking the gateway.
	ack, _, _, _ = runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-1", "input": input,
	}))
	if ack.Error == nil || ack.Error.Code != "TRIAL_ALREADY_SUBMITTED" || portal.calls != 1 {
		t.Fatalf("duplicate stream replayed: ack=%+v calls=%d", ack, portal.calls)
	}

	// Mid-stream disconnect produces MODEL_RESULT_UNKNOWN and keeps effect lock until acknowledged.
	portal.lostReply = true
	ack, deltas, finalRes, streamErr = runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-2", "input": input,
	}))
	if ack.Error != nil || streamErr == nil || streamErr.Code != "MODEL_RESULT_UNKNOWN" || len(deltas) != 2 || finalRes != nil {
		t.Fatalf("expected unknown stream error after partial deltas: ack=%+v err=%+v deltas=%+v final=%+v", ack, streamErr, deltas, finalRes)
	}
	ack, _, _, _ = runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-3", "input": input,
	}))
	if ack.Error == nil || ack.Error.Code != "MODEL_RECONCILIATION_REQUIRED" || portal.calls != 2 {
		t.Fatalf("reconciliation gate bypassed: ack=%+v calls=%d", ack, portal.calls)
	}
	portal.lostReply = false
	ack, _, finalRes, streamErr = runModelStreamRPC(t, c, makeReq("", map[string]any{
		"model": "model-x", "key_id": "k1", "idempotency_key": "s-3", "resend_after": "s-2", "input": input,
	}))
	if ack.Error != nil || streamErr != nil || finalRes == nil || finalRes.Answer != "hello bupt" || portal.calls != 3 {
		t.Fatalf("acknowledged stream retry failed: ack=%+v err=%+v final=%+v calls=%d", ack, streamErr, finalRes, portal.calls)
	}

	// Prompt and reply text must never be written into the controller vault.
	for _, v := range c.Vault.(*coreVault).values {
		if strings.Contains(string(v), "say hello") || strings.Contains(string(v), "hello bupt") {
			t.Fatal("streaming trial transcript persisted to vault")
		}
	}
}
