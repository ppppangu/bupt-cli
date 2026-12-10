package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/feedback"
)

type fakeRemoteExitError struct{ code int }

func (e fakeRemoteExitError) Error() string         { return "remote command exited" }
func (e fakeRemoteExitError) RemoteExitStatus() int { return e.code }

func noopBackend() *fixtureBackend {
	return &fixtureBackend{reply: func(_ context.Context, _ string, _ map[string]any) (any, error) {
		return map[string]any{}, nil
	}}
}

func TestFreeARMRateLabel(t *testing.T) {
	if got := formatDailyRate("0"); got != "0 积分/天（平台免费）" {
		t.Fatalf("unexpected zero rate label: %q", got)
	}
	if got := formatDailyRate("0.00"); got != "0.00 积分/天（平台免费）" {
		t.Fatalf("unexpected 0.00 rate label: %q", got)
	}
	if got := formatDailyRate("12.5"); got != "12.5 积分/天" {
		t.Fatalf("unexpected non-zero rate label: %q", got)
	}
}

func TestSSHPrepareAndAutoConnectFlow(t *testing.T) {
	inst := domain.Instance{
		ID: "101", Name: "gpu-lab", State: "running", Reserved: true, Managed: true,
		Nodes: []domain.Node{{
			ID: "7", Name: "n1", State: "running",
			Resources: map[string]any{"gpu": 100, "cpu": 8, "memory": 32768},
			Storages:  []map[string]any{{"storageName": "云盘", "mountPath": "/root/work"}},
		}},
	}
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "status.get":
			return domain.StatusReport{Source: "live", Instances: []domain.Instance{inst}}, nil
		case "route.get":
			if p["repair"] != true || p["target"] != "101" || p["node"] != "7" {
				t.Fatalf("unexpected route.get params: %+v", p)
			}
			return domain.Route{InstanceID: "101", NodeID: "7", Kind: "direct", State: "ready", Username: "student"}, nil
		default:
			return map[string]any{}, nil
		}
	}}
	w := fixtureWorkspace(t, b)
	var launched []TerminalAction
	w.Foreground = func(_ context.Context, a TerminalAction) error {
		launched = append(launched, a)
		return nil
	}
	w.report = domain.StatusReport{Source: "live", Instances: []domain.Instance{inst}}
	w.instancePage("101")

	sshRow, ok := objectRow(t, w, "ssh/7")
	if !ok || sshRow.title != "准备并连接 SSH" {
		t.Fatalf("expected 准备并连接 SSH row, got %+v", sshRow)
	}
	hubRow, ok := objectRow(t, w, "connect-hub")
	if !ok || hubRow.hotkey != 'c' {
		t.Fatalf("expected connect-hub row with hotkey c, got %+v", hubRow)
	}

	click(t, w, "ssh/7")
	waitFor(t, w, func() bool { return len(launched) == 1 })
	if launched[0].Name != "ssh" || launched[0].Meta["display_name"] != "gpu-lab" || launched[0].Meta["route_kind"] != "直连" || !strings.Contains(launched[0].Meta["mounts"], "/root/work") {
		t.Fatalf("unexpected auto-launched SSH action: %+v", launched[0])
	}
	if !strings.Contains(w.notice, "已退出 gpu-lab 的 SSH") || !strings.Contains(w.notice, "仍在运行计费") {
		t.Fatalf("expected billing-aware SSH exit notice, got %q", w.notice)
	}
	if !readyRoute(w.report.Routes, "101", "7") {
		t.Fatal("prepared route was not cached into workspace report")
	}
}

func TestSSHInteractiveNonZeroExitAndForwardCancel(t *testing.T) {
	w := fixtureWorkspace(t, noopBackend())
	w.Foreground = func(_ context.Context, a TerminalAction) error {
		if a.Name == "forward" {
			return context.Canceled
		}
		return fakeRemoteExitError{code: 1}
	}
	ok := w.foreground(TerminalAction{Name: "ssh", Args: []string{"101"}, Meta: map[string]string{"display_name": "lab"}})
	if !ok {
		t.Fatal("interactive shell non-zero exit should not be treated as SSH connection failure")
	}
	if w.current().title == "SSH 连接遇到问题" {
		t.Fatal("interactive shell exit wrongly opened SSH failure screen")
	}
	if !strings.Contains(w.notice, "已退出 lab 的 SSH") {
		t.Fatalf("unexpected SSH exit notice: %q", w.notice)
	}

	ok = w.foreground(TerminalAction{Name: "forward", Args: []string{"101", "8888"}})
	if !ok || !strings.Contains(w.notice, "已停止端口转发") {
		t.Fatalf("Ctrl+C stopping forward should be clean, ok=%v notice=%q", ok, w.notice)
	}
}

func TestSSHTmuxMissingOffersPlainSSHFallback(t *testing.T) {
	w := fixtureWorkspace(t, noopBackend())
	var launched []TerminalAction
	w.Foreground = func(_ context.Context, a TerminalAction) error {
		launched = append(launched, a)
		if a.Options["session"] != "" {
			return fakeRemoteExitError{code: 127}
		}
		return nil
	}
	w.foreground(TerminalAction{
		Name:    "ssh",
		Args:    []string{"101"},
		Options: map[string]string{"node": "7", "session": "work", "reconnect": "true"},
		Meta:    map[string]string{"display_name": "arm-box"},
	})
	if w.current().title != "远端未安装 tmux" {
		t.Fatalf("expected tmux missing page, got %q", w.current().title)
	}
	click(t, w, "plain-ssh")
	if len(launched) != 2 || launched[1].Options["session"] != "" || launched[1].Options["node"] != "7" {
		t.Fatalf("expected plain SSH fallback without session, got %+v", launched)
	}
}

func TestSSHFailureGuidesByErrorCodeAndLiveStopDetection(t *testing.T) {
	inst := domain.Instance{
		ID: "101", Name: "gpu-lab", State: "running",
		Nodes: []domain.Node{{ID: "7", Name: "n1", State: "running"}},
	}
	cases := []struct {
		code    string
		wantRow string
	}{
		{"CONSOLE_LOGIN_REQUIRED", "save-access-pass"},
		{"RELAY_REQUIRED", "fallback-console"},
		{"SSH_HOST_KEY_MISMATCH", "prepare-ssh"},
		{"SSH_NOT_READY", "prepare-ssh"},
		{"GATEWAY_AUTH_EXPIRED", "relogin"},
		{"SSH_TRANSPORT", "retry-tmux"},
	}
	for _, tc := range cases {
		w := fixtureWorkspace(t, noopBackend())
		w.report = domain.StatusReport{Source: "live", Instances: []domain.Instance{inst}}
		action := w.sshAction(inst, inst.Nodes[0], "", false)
		w.sshFailure(action, feedback.Incident{Code: tc.code, Operation: "ssh"})
		if _, ok := objectRow(t, w, tc.wantRow); !ok {
			t.Errorf("code %s: expected action row %q, got %+v", tc.code, tc.wantRow, computeRowTitles(w.view(w.current()).rows))
		}
	}

	// Mid-session stop detection: once report updates to stopped, retry-ssh disappears.
	w := fixtureWorkspace(t, noopBackend())
	w.report = domain.StatusReport{Source: "live", Instances: []domain.Instance{inst}}
	w.sshFailure(w.sshAction(inst, inst.Nodes[0], "", false), feedback.Incident{Code: "SSH_TRANSPORT", Operation: "ssh"})
	if _, ok := objectRow(t, w, "retry-ssh"); !ok {
		t.Fatal("expected retry-ssh while running")
	}
	w.report.Instances[0].State = "stopped"
	if _, ok := objectRow(t, w, "retry-ssh"); ok {
		t.Fatal("stopped server should hide retry-ssh")
	}
	if _, ok := objectRow(t, w, "refresh-back"); !ok {
		t.Fatal("stopped server should offer refresh-back")
	}
}

func TestConnectHubTmuxVSCodeMultiNodeAndCached(t *testing.T) {
	inst := domain.Instance{
		ID: "101", Name: "gpu-lab", State: "running", Reserved: true,
		Nodes: []domain.Node{{ID: "7", Name: "n1", State: "running"}},
	}
	report := domain.StatusReport{
		Source:    "live",
		Instances: []domain.Instance{inst},
		Routes:    []domain.Route{{InstanceID: "101", NodeID: "7", Kind: "direct", State: "ready"}},
	}
	w := fixtureWorkspace(t, &fixtureBackend{reply: func(_ context.Context, method string, _ map[string]any) (any, error) {
		if method == "status.get" {
			return report, nil
		}
		return map[string]any{}, nil
	}})
	w.report = report
	var launched TerminalAction
	w.Foreground = func(_ context.Context, a TerminalAction) error {
		launched = a
		return nil
	}
	var localMethod string
	var localParams map[string]any
	w.LocalAction = func(_ context.Context, method string, params map[string]any) (json.RawMessage, error) {
		localMethod, localParams = method, params
		return json.Marshal(map[string]any{
			"aliases":    []string{params["alias"].(string)},
			"path":       "/home/u/.ssh/bupt/bupt.conf",
			"ssh_config": "/home/u/.ssh/config",
			"backups":    []string{"/home/u/.ssh/config.bak"},
		})
	}

	w.connectHubPage(inst)
	// 1. tmux picker
	click(t, w, "hub-tmux")
	click(t, w, "tmux-work")
	if launched.Name != "ssh" || launched.Options["session"] != "work" || launched.Options["reconnect"] != "true" {
		t.Fatalf("expected tmux work reconnect launch, got %+v", launched)
	}

	// 2. VS Code / ssh-config install
	click(t, w, "hub-vscode")
	if w.input == nil || string(w.input.value) != "bupt-gpu-lab" {
		t.Fatalf("expected default alias prompt bupt-gpu-lab, got %+v", w.input)
	}
	if err := w.input.done("bupt-gpu-lab"); err != nil {
		t.Fatal(err)
	}
	w.input = nil
	waitFor(t, w, func() bool { return w.current().title == "VS Code / 本机 SSH 已配置" })
	if localMethod != "ssh-config.install" || localParams["alias"] != "bupt-gpu-lab" || localParams["target"] != "101" {
		t.Fatalf("unexpected local ssh-config call: %s %+v", localMethod, localParams)
	}
	if _, ok := objectRow(t, w, "copy-ssh"); !ok {
		t.Fatal("expected copy-ssh action on configured result page")
	}

	// 3. Multi-node picker
	multi := domain.Instance{
		ID: "202", Name: "cluster", State: "running",
		Nodes: []domain.Node{
			{ID: "1", Name: "master", State: "running"},
			{ID: "2", Name: "worker", State: "running"},
		},
	}
	w.report.Instances = append(w.report.Instances, multi)
	w.connectHubPage(multi)
	if !strings.HasPrefix(w.current().title, "选择连接节点") {
		t.Fatalf("expected multi-node selector, got %q", w.current().title)
	}
	if _, ok := objectRow(t, w, "node-connect/2"); !ok {
		t.Fatal("expected worker node option")
	}

	// 4. Cached mode offers read-only reference commands
	w.Cached = true
	w.instancePage("101")
	if _, ok := objectRow(t, w, "connect-hub"); !ok {
		t.Fatal("expected read-only connect-hub command reference in cached mode")
	}
	click(t, w, "connect-hub")
	if _, ok := objectRow(t, w, "action/ssh"); ok {
		t.Fatal("cached connect-hub must not expose live SSH action")
	}
}

func TestExtendLeaseUsesLocalSetOrRenewWithExtendDeadline(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	// Case A: Platform expiry already covers +1h -> uses lease.set directly.
	var seenMethod string
	var seenParams map[string]any
	instA := domain.Instance{ID: "101", Name: "arm-a", State: "running", Reserved: true, Managed: true, ExpiresAt: now.Add(3 * time.Hour)}
	runA := domain.Run{ID: "run-a", InstanceID: "101", State: "ready", Phase: "active", CreatedAt: now, Deadline: now.Add(30 * time.Minute), PolicyRevision: 1}
	wA := fixtureWorkspace(t, &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "lease.set" || method == "lease.renew" {
			seenMethod, seenParams = method, p
			return map[string]any{"dry_run": true}, nil
		}
		return domain.StatusReport{Source: "live", Instances: []domain.Instance{instA}, Runs: []domain.Run{runA}}, nil
	}})
	wA.report = domain.StatusReport{Source: "live", Instances: []domain.Instance{instA}, Runs: []domain.Run{runA}}
	wA.instancePage("101")
	click(t, wA, "renew-lease")
	click(t, wA, "1h")
	waitFor(t, wA, func() bool { return seenMethod != "" })
	if seenMethod != "lease.set" {
		t.Fatalf("expected local lease.set when platform expiry covers extension, got %s %+v", seenMethod, seenParams)
	}

	// Case B: Platform expiry equals deadline -> uses lease.renew with extend_deadline=true.
	seenMethod, seenParams = "", nil
	instB := domain.Instance{ID: "102", Name: "arm-b", State: "running", Reserved: true, Managed: true, ExpiresAt: now.Add(15 * time.Minute)}
	runB := domain.Run{ID: "run-b", InstanceID: "102", State: "ready", Phase: "active", CreatedAt: now, Deadline: now.Add(15 * time.Minute), PolicyRevision: 1}
	wB := fixtureWorkspace(t, &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "lease.set" || method == "lease.renew" {
			seenMethod, seenParams = method, p
			return map[string]any{"dry_run": true}, nil
		}
		return domain.StatusReport{Source: "live", Instances: []domain.Instance{instB}, Runs: []domain.Run{runB}}, nil
	}})
	wB.report = domain.StatusReport{Source: "live", Instances: []domain.Instance{instB}, Runs: []domain.Run{runB}}
	wB.instancePage("102")
	click(t, wB, "renew-lease")
	click(t, wB, "2h")
	waitFor(t, wB, func() bool { return seenMethod != "" })
	if seenMethod != "lease.renew" || seenParams["extend_deadline"] != true || seenParams["duration"] != "2h" {
		t.Fatalf("expected lease.renew with extend_deadline=true, got %s %+v", seenMethod, seenParams)
	}
}
