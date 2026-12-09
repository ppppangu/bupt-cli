package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
)

func TestAgentLoginDisplaysOnePrivateChallengePerStep(t *testing.T) {
	web := domain.AuthChallenge{Stage: "webvpn", State: "waiting", RequiredAction: "scan_qr", PollAfterMS: 1500, URL: "https://example.invalid/private-vpn", ExpiresAt: time.Now().Add(time.Minute)}
	sso := web
	sso.Stage, sso.URL = "university_sso", "https://example.invalid/private-sso"
	rotated := sso
	rotated.URL += "-new"
	complete := domain.AuthChallenge{Stage: "complete", State: "authenticated", RequiredAction: "none"}
	stages := []domain.AuthChallenge{web, web, sso, rotated, complete, complete}
	b := &fakeBackend{call: func(_ context.Context, method string, p map[string]any) (any, error) {
		n := len(stages)
		want := "auth.poll"
		if n == 6 || n == 1 {
			want = "auth.start"
		}
		if n == 0 || method != want || len(p) != 0 {
			t.Fatalf("unexpected RPC %s %v", method, p)
		}
		ch := stages[0]
		stages = stages[1:]
		return ch, nil
	}}
	opts, out, diag := testOptions(t, b)
	opts.Interactive = func() bool { return true }
	opts.In = failOnRead{t}
	var opened string
	opts.OpenImage = func(_ context.Context, p string) error { opened = p; return errors.New("no desktop") }
	var paths []string
	for i := 0; i < 6; i++ {
		args := []string{"auth", "poll", "--agent"}
		if i == 0 || i == 5 {
			args = []string{"login", "--agent"}
		}
		if i == 3 {
			args = append(args, "--open")
		}
		out.Reset()
		diag.Reset()
		if code := executeTest(t, opts, args...); code != 0 || diag.Len() != 0 || strings.Contains(out.String(), "example.invalid") {
			t.Fatal(code, diag.String(), out.String())
		}
		var step agentLoginStep
		if err := json.Unmarshal(out.Bytes(), &step); err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			path := step.QRFile
			if !filepath.IsAbs(path) || step.PollAfterMS != 1500 || !step.ExpiresAt.Equal(web.ExpiresAt) {
				t.Fatal(step)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal(info, err)
			}
			dir, err := os.Stat(filepath.Dir(path))
			if err != nil || dir.Mode().Perm() != 0700 {
				t.Fatal(dir, err)
			}
			paths = append(paths, path)
		} else if step.QRFile != "" || step.Stage != "complete" || step.PollAfterMS != 0 {
			t.Fatal(step)
		}
		if i < 3 && opened != "" {
			t.Fatal("implicit viewer", opened)
		}
		if i == 3 {
			if opened != step.QRFile || !strings.Contains(step.Hint, "手动") {
				t.Fatal(step)
			}
			before := time.Now().Add(-time.Minute)
			if err := os.Chtimes(paths[0], before, before); err != nil {
				t.Fatal(err)
			}
		}
	}
	if paths[0] != paths[1] || paths[1] == paths[2] || paths[2] == paths[3] {
		t.Fatal(paths)
	}
	if _, err := os.Stat(paths[0]); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expired QR retained", err)
	}
	if _, err := os.Stat(paths[3]); err != nil {
		t.Fatal("valid QR removed", err)
	}
}

func TestAgentPollRequiresUserForExpiredOrTakeover(t *testing.T) {
	for _, tc := range []struct{ state, code, hint string }{{"expired", "AUTH_REQUIRED", "login --agent"}, {"confirmation_required", "AUTH_CONFIRM_REQUIRED", "--take-over"}} {
		b := &fakeBackend{call: func(context.Context, string, map[string]any) (any, error) {
			return domain.AuthChallenge{Stage: "webvpn", State: tc.state, URL: "https://example.invalid/private"}, nil
		}}
		opts, out, diag := testOptions(t, b)
		if code := executeTest(t, opts, "auth", "poll", "--agent"); code != 1 || out.Len() != 0 || !json.Valid(diag.Bytes()) || !strings.Contains(diag.String(), tc.code) || !strings.Contains(diag.String(), tc.hint) || strings.Contains(diag.String(), "example.invalid") || len(b.calls) != 1 {
			t.Fatal(code, out.String(), diag.String(), b.calls)
		}
	}
}

func TestAgentPollWaitChangeTransitionsAndTimeout(t *testing.T) {
	exp := time.Now().Add(time.Minute)
	web := domain.AuthChallenge{Stage: "webvpn", State: "waiting", RequiredAction: "scan_qr", PollAfterMS: 10, URL: "https://example.invalid/vpn", ExpiresAt: exp}
	sso := domain.AuthChallenge{Stage: "university_sso", State: "waiting", RequiredAction: "scan_qr", PollAfterMS: 10, URL: "https://example.invalid/sso", ExpiresAt: exp}
	done := domain.AuthChallenge{Stage: "complete", State: "authenticated", RequiredAction: "none"}

	// Case 1: waits until stage changes from webvpn -> university_sso, then returns immediately.
	seq := []domain.AuthChallenge{web, web, sso}
	b := &fakeBackend{call: func(context.Context, string, map[string]any) (any, error) {
		ch := seq[0]
		if len(seq) > 1 {
			seq = seq[1:]
		}
		return ch, nil
	}}
	opts, out, diag := testOptions(t, b)
	start := time.Now()
	if code := executeTest(t, opts, "auth", "poll", "--agent", "--wait-change", "2s"); code != 0 || diag.Len() != 0 {
		t.Fatalf("code=%d diag=%s out=%s", code, diag.String(), out.String())
	}
	if time.Since(start) > time.Second {
		t.Fatalf("expected immediate return on transition, waited %v", time.Since(start))
	}
	var step agentLoginStep
	if err := json.Unmarshal(out.Bytes(), &step); err != nil {
		t.Fatal(err)
	}
	if step.Stage != "university_sso" || step.Changed == nil || !*step.Changed || step.QRFile == "" {
		t.Fatalf("unexpected step: %+v", step)
	}

	// Case 2: already changed since previous step (login --agent emitted webvpn, next poll sees sso on call #1 -> returns immediately without sleeping).
	seq2 := []domain.AuthChallenge{web, sso}
	b2 := &fakeBackend{call: func(context.Context, string, map[string]any) (any, error) {
		ch := seq2[0]
		if len(seq2) > 1 {
			seq2 = seq2[1:]
		}
		return ch, nil
	}}
	opts2, out2, diag2 := testOptions(t, b2)
	if code := executeTest(t, opts2, "login", "--agent"); code != 0 || diag2.Len() != 0 {
		t.Fatalf("login failed: %d %s", code, diag2.String())
	}
	out2.Reset()
	b2.calls = nil
	start = time.Now()
	if code := executeTest(t, opts2, "auth", "poll", "--agent", "--wait-change", "5s"); code != 0 || diag2.Len() != 0 {
		t.Fatalf("poll failed: %d %s", code, diag2.String())
	}
	if len(b2.calls) != 1 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("expected single immediate poll when stage already changed, calls=%d elapsed=%v", len(b2.calls), time.Since(start))
	}
	var step2 agentLoginStep
	if err := json.Unmarshal(out2.Bytes(), &step2); err != nil {
		t.Fatal(err)
	}
	if step2.Stage != "university_sso" || step2.Changed == nil || !*step2.Changed {
		t.Fatalf("unexpected step2: %+v", step2)
	}

	// Case 3: timeout with no change returns current step with exit 0 and changed=false.
	b3 := &fakeBackend{call: func(context.Context, string, map[string]any) (any, error) {
		return web, nil
	}}
	opts3, out3, diag3 := testOptions(t, b3)
	if code := executeTest(t, opts3, "auth", "poll", "--agent", "--wait-change", "35ms"); code != 0 || diag3.Len() != 0 {
		t.Fatalf("timeout poll failed: %d %s", code, diag3.String())
	}
	var step3 agentLoginStep
	if err := json.Unmarshal(out3.Bytes(), &step3); err != nil {
		t.Fatal(err)
	}
	if step3.Stage != "webvpn" || step3.Changed == nil || *step3.Changed {
		t.Fatalf("expected changed=false on timeout, got %+v", step3)
	}

	// Case 4: transitions to complete cleanly.
	seq4 := []domain.AuthChallenge{sso, done}
	b4 := &fakeBackend{call: func(context.Context, string, map[string]any) (any, error) {
		ch := seq4[0]
		if len(seq4) > 1 {
			seq4 = seq4[1:]
		}
		return ch, nil
	}}
	opts4, out4, diag4 := testOptions(t, b4)
	if code := executeTest(t, opts4, "auth", "poll", "--agent", "--wait-change", "2s"); code != 0 || diag4.Len() != 0 {
		t.Fatalf("complete poll failed: %d %s", code, diag4.String())
	}
	var step4 agentLoginStep
	if err := json.Unmarshal(out4.Bytes(), &step4); err != nil {
		t.Fatal(err)
	}
	if step4.Stage != "complete" || step4.State != "authenticated" || step4.Changed == nil || !*step4.Changed {
		t.Fatalf("expected complete step, got %+v", step4)
	}
}

func TestAgentPollWaitChangeValidation(t *testing.T) {
	opts, _, diag := testOptions(t, &fakeBackend{})
	if code := executeTest(t, opts, "auth", "poll", "--wait-change", "5s"); code != 2 {
		t.Fatalf("expected usage error without --agent, got %d %s", code, diag.String())
	}
	diag.Reset()
	if code := executeTest(t, opts, "auth", "poll", "--agent", "--wait-change", "-1s"); code != 2 {
		t.Fatalf("expected usage error for negative duration, got %d %s", code, diag.String())
	}
}
