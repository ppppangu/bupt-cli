package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/skip2/go-qrcode"
	"github.com/spf13/cobra"
)

func addAgentLoginFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("agent", false, "立即返回当前扫码步骤和私有 PNG 路径，默认输出 JSON")
	cmd.Flags().Bool("open", false, "用本机图片查看器打开当前二维码")
	for _, flag := range []string{"wait", "local", "gateway-only", "sso-password", "username", "credentials-stdin", "password-stdin"} {
		if cmd.Flags().Lookup(flag) != nil {
			cmd.MarkFlagsMutuallyExclusive("agent", flag)
		}
	}
}

func agentLoginRequested(cmd *cobra.Command) bool {
	if cmd == nil {
		return false
	}
	value, _ := cmd.Flags().GetBool("agent")
	return value
}

// A CLI-local projection. Raw challenge URLs and password forms belong to
// the controller protocol, not to the agent transcript.
type agentLoginStep struct {
	Stage          string    `json:"stage"`
	State          string    `json:"state"`
	RequiredAction string    `json:"required_action"`
	PollAfterMS    int       `json:"poll_after_ms"`
	ExpiresAt      time.Time `json:"expires_at,omitzero"`
	QRFile         string    `json:"qr_file,omitempty"`
	Changed        *bool     `json:"changed,omitempty"`
	Hint           string    `json:"hint,omitempty"`
}

func (a *app) agentStepFingerprint(ch domain.AuthChallenge) string {
	sum := sha256.Sum256([]byte(a.cfg.Selected + "\x00" + ch.Stage + "\x00" + ch.State + "\x00" + ch.RequiredAction + "\x00" + ch.URL))
	return hex.EncodeToString(sum[:])
}

func (a *app) agentStepCursorPath() (string, error) {
	dir, err := filepath.Abs(a.loginQRDir())
	if err != nil {
		return "", err
	}
	profileDigest := sha256.Sum256([]byte(a.cfg.Selected))
	return filepath.Join(dir, fmt.Sprintf("step-%x.txt", profileDigest)), nil
}

func (a *app) readAgentStepCursor() string {
	path, err := a.agentStepCursorPath()
	if err != nil {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || !info.ModTime().After(time.Now()) {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (a *app) writeAgentStepCursor(fp string, expires time.Time) {
	if a.dryRun {
		return
	}
	path, err := a.agentStepCursorPath()
	if err != nil {
		return
	}
	if fp == "" {
		_ = os.Remove(path)
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return
	}
	f, err := os.CreateTemp(dir, ".step-")
	if err != nil {
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.WriteString(fp + "\n"); err != nil {
		_ = f.Close()
		return
	}
	if err := f.Chmod(0600); err != nil {
		_ = f.Close()
		return
	}
	if err := f.Close(); err != nil {
		return
	}
	if expires.IsZero() {
		expires = time.Now().Add(10 * time.Minute)
	}
	_ = os.Chtimes(tmp, time.Now(), expires)
	_ = os.Rename(tmp, path)
}

func validateAgentChallenge(ch domain.AuthChallenge) error {
	if err := authChallengeError(ch); err != nil {
		var problem *domain.Error
		if errors.As(err, &problem) && problem.Code != "AUTH_CONFIRM_REQUIRED" {
			problem.Hint = "bupt login --agent"
		}
		return err
	}
	if ch.Kind == domain.CampusPasswordKind {
		return &domain.Error{Code: "AUTH_INPUT_REQUIRED", Message: "当前登录正在等待统一认证密码", Hint: "在交互终端运行 bupt auth poll --wait，或用 bupt login --agent 发起扫码登录"}
	}
	if ch.Stage == "" || ch.State == "" || (ch.Stage == "complete") != (ch.State == "authenticated") {
		return domain.E("PROTOCOL_ERROR", "控制器返回了不完整的登录状态")
	}
	if ch.Stage != "complete" && !ch.ExpiresAt.IsZero() && !time.Now().Before(ch.ExpiresAt) {
		return &domain.Error{Code: "AUTH_REQUIRED", Message: "二维码已过期", Hint: "bupt login --agent"}
	}
	return nil
}

func (a *app) agentLogin(cmd *cobra.Command, method string) error {
	if a.dryRun {
		return a.callAndPrint(cmd, method, nil)
	}
	a.cleanLoginQRs()
	var waitChange time.Duration
	if f := cmd.Flags().Lookup("wait-change"); f != nil {
		waitChange, _ = cmd.Flags().GetDuration("wait-change")
	}
	signalCtx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var ch domain.AuthChallenge
	if err := a.rpc(signalCtx, method, nil, &ch); err != nil {
		return err
	}
	if err := validateAgentChallenge(ch); err != nil {
		return err
	}
	prevFP := ""
	if method == "auth.poll" {
		prevFP = a.readAgentStepCursor()
	}
	fp := a.agentStepFingerprint(ch)
	var changedPtr *bool
	if waitChange > 0 && ch.Stage != "complete" {
		// If the stage, state, or QR already changed since the last step shown to the agent,
		// return immediately so a newly issued second-stage QR is displayed without delay.
		changed := prevFP != "" && fp != prevFP
		if !changed {
			baseline := fp
			deadline := time.Now().Add(waitChange)
			for time.Now().Before(deadline) {
				delay := time.Duration(ch.PollAfterMS) * time.Millisecond
				if delay <= 0 {
					delay = time.Second
				}
				if remaining := time.Until(deadline); remaining < delay {
					delay = remaining
				}
				if delay <= 0 {
					break
				}
				timer := time.NewTimer(delay)
				select {
				case <-signalCtx.Done():
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					return signalCtx.Err()
				case <-timer.C:
				}
				var next domain.AuthChallenge
				if err := a.rpc(signalCtx, "auth.poll", nil, &next); err != nil {
					return err
				}
				if err := validateAgentChallenge(next); err != nil {
					return err
				}
				ch = next
				fp = a.agentStepFingerprint(ch)
				if ch.Stage == "complete" || fp != baseline {
					changed = true
					break
				}
			}
		}
		changedPtr = &changed
	} else if waitChange > 0 && ch.Stage == "complete" {
		changed := true
		changedPtr = &changed
	}

	step := agentLoginStep{
		Stage:          ch.Stage,
		State:          ch.State,
		RequiredAction: ch.RequiredAction,
		PollAfterMS:    ch.PollAfterMS,
		ExpiresAt:      ch.ExpiresAt,
		Changed:        changedPtr,
	}
	if ch.Stage == "complete" {
		step.PollAfterMS = 0
		a.writeAgentStepCursor("", time.Time{})
		return a.emit(step)
	}
	a.writeAgentStepCursor(fp, ch.ExpiresAt)
	step.Hint = "bupt auth poll --agent --wait-change 15s"
	if step.PollAfterMS <= 0 {
		step.PollAfterMS = 1000
	}
	if ch.URL == "" {
		return a.emit(step)
	}
	qr, err := qrcode.New(ch.URL, qrcode.Medium)
	if err != nil {
		return err
	}
	open, _ := cmd.Flags().GetBool("open")
	base, _ := cmd.Flags().GetString("qr-file")
	if base != "" {
		renderer := newAuthChallengeRenderer(a.options.Err, false, base, "")
		step.QRFile, err = renderer.writeQR(ch.Stage, qr)
		if err == nil {
			step.QRFile, err = filepath.Abs(step.QRFile)
		}
	} else if a.format != "table" || open {
		step.QRFile, err = a.cacheLoginQR(ch, qr)
	}
	if err != nil {
		return &domain.Error{Code: "QR_FILE_UNAVAILABLE", Message: err.Error(), Hint: "bupt auth poll --agent --output table"}
	}
	if step.QRFile != "" && !open {
		step.Hint = "向用户展示新的 qr_file，随后运行 bupt auth poll --agent --wait-change 15s"
	}
	if open && a.openImage(cmd.Context(), step.QRFile) != nil {
		step.Hint = "请手动打开 qr_file，扫码后运行 bupt auth poll --agent --wait-change 15s"
	}
	if a.format == "table" {
		fmt.Fprintln(a.options.Out, authStageLabel(ch.Stage))
		fmt.Fprintln(a.options.Out, qr.ToSmallString(false))
	}
	return a.emit(step)
}

var managedQRName = regexp.MustCompile(`^(?:qr-[0-9a-f]{64}\.png|step-[0-9a-f]{64}\.txt)$`)

func (a *app) loginQRDir() string { return filepath.Join(a.cfg.Paths.StateDir, "login-qr") }

// Only automatically named regular files in the private QR directory are
// eligible. Their modification time records the expiry of the challenge.
func (a *app) cleanLoginQRs() {
	if a.dryRun {
		return
	}
	dir := a.loginQRDir()
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	now := time.Now()
	for _, entry := range entries {
		if !managedQRName.MatchString(entry.Name()) {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && !info.ModTime().After(now) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func (a *app) cacheLoginQR(ch domain.AuthChallenge, qr *qrcode.QRCode) (string, error) {
	dir, err := filepath.Abs(a.loginQRDir())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return "", domain.E("INSECURE_PERMISSIONS", "二维码目录需要 0700 权限")
	}
	digest := sha256.Sum256([]byte(a.cfg.Selected + "\x00" + ch.Stage + "\x00" + ch.URL))
	path := filepath.Join(dir, fmt.Sprintf("qr-%x.png", digest))
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return "", domain.E("UNSAFE_PATH", "二维码路径需要私有普通文件")
		}
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	// Concurrent polls must only see complete images.
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	writeErr := qr.Write(320, f)
	closeErr := f.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	expires := ch.ExpiresAt
	if expires.IsZero() {
		expires = time.Now().Add(10 * time.Minute)
	}
	if err := os.Chtimes(f.Name(), time.Now(), expires); err != nil {
		return "", err
	}
	return path, os.Rename(f.Name(), path)
}
