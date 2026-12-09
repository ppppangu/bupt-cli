package control

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
)

func (c *Controller) agentGuard() domain.AgentGuard {
	cfg := c.Configuration()
	if cfg == nil {
		return domain.AgentGuard{}
	}
	return cfg.AgentGuard
}

func guardPointsLimit(g domain.AgentGuard) (*big.Rat, string) {
	raw := strings.TrimSpace(string(g.MaxPointsPerDay))
	if raw == "" {
		return nil, ""
	}
	return dailyPoints(raw)
}

func guardMaxRuntime(g domain.AgentGuard) (time.Duration, bool) {
	if g.MaxRuntime == "" {
		return 0, false
	}
	d, err := time.ParseDuration(g.MaxRuntime)
	if err != nil || d <= 0 {
		return 0, false
	}
	return d, true
}

func guardAutoRenewForbidden(g domain.AgentGuard) bool {
	return g.AllowAutoRenew != nil && !*g.AllowAutoRenew
}

func baseGuardEvaluation(g domain.AgentGuard) *domain.GuardEvaluation {
	if !g.Configured() {
		return nil
	}
	return &domain.GuardEvaluation{
		Configured:      true,
		Allowed:         true,
		MaxPointsPerDay: strings.TrimSpace(string(g.MaxPointsPerDay)),
		MaxRuntime:      g.MaxRuntime,
		AllowAutoRenew:  g.AllowAutoRenew,
	}
}

func mergeGuardEvaluation(preview map[string]any, g domain.AgentGuard, violations ...domain.GuardViolation) {
	if preview == nil || !g.Configured() {
		return
	}
	eval, ok := preview["guard"].(*domain.GuardEvaluation)
	if !ok || eval == nil {
		eval = baseGuardEvaluation(g)
	}
	seen := map[string]bool{}
	for _, existing := range eval.Violations {
		seen[existing.Code] = true
	}
	for _, v := range violations {
		if !seen[v.Code] {
			eval.Violations = append(eval.Violations, v)
			seen[v.Code] = true
		}
	}
	eval.Allowed = len(eval.Violations) == 0
	preview["guard"] = eval
}

func guardError(v domain.GuardViolation) *domain.Error {
	hint := "缩短申请参数，或在 ~/.bupt/config.toml 中调整 [agent_guard] 后执行 bupt agent reload"
	if v.Code == "GUARD_COST_LIMIT_EXCEEDED" {
		hint = "选择更低价格规格，或在 ~/.bupt/config.toml 中调整 agent_guard.max_points_per_day 后执行 bupt agent reload"
	}
	return &domain.Error{Code: v.Code, Message: v.Message, Hint: hint}
}

func (c *Controller) checkGuardPolicy(profile, target string, start, deadline time.Time, policy domain.RunPolicy, preview map[string]any) error {
	g := c.agentGuard()
	if !g.Configured() {
		return nil
	}
	var violations []domain.GuardViolation
	if maxDur, ok := guardMaxRuntime(g); ok && !deadline.IsZero() {
		requested := deadline.Sub(start)
		if requested > maxDur {
			violations = append(violations, domain.GuardViolation{
				Code:    "GUARD_RUNTIME_LIMIT_EXCEEDED",
				Message: fmt.Sprintf("请求运行时限 %s 超过全局硬护栏 agent_guard.max_runtime (%s)", requested.Round(time.Second), g.MaxRuntime),
			})
		}
	}
	if guardAutoRenewForbidden(g) && policy.AutoRenew {
		violations = append(violations, domain.GuardViolation{
			Code:    "GUARD_AUTO_RENEW_FORBIDDEN",
			Message: "全局硬护栏 agent_guard.allow_auto_renew=false 禁止开启自动续期",
		})
	}
	if preview != nil {
		mergeGuardEvaluation(preview, g, violations...)
		return nil
	}
	if len(violations) > 0 {
		v := violations[0]
		c.Audit("guard.rejected", profile, target, "", "", v.Code+": "+v.Message)
		return guardError(v)
	}
	return nil
}

func (c *Controller) checkGuardCost(profile, target string, price *big.Rat, priceRaw string, preview map[string]any) error {
	g := c.agentGuard()
	if !g.Configured() {
		return nil
	}
	var violations []domain.GuardViolation
	if limit, limitRaw := guardPointsLimit(g); limit != nil && price != nil && price.Cmp(limit) > 0 {
		violations = append(violations, domain.GuardViolation{
			Code:    "GUARD_COST_LIMIT_EXCEEDED",
			Message: fmt.Sprintf("学校最新日价 %s 积分/天超过全局硬护栏 agent_guard.max_points_per_day (%s 积分/天)", priceRaw, limitRaw),
		})
	}
	if preview != nil {
		mergeGuardEvaluation(preview, g, violations...)
		return nil
	}
	if len(violations) > 0 {
		v := violations[0]
		c.Audit("guard.rejected", profile, target, "", "", v.Code+": "+v.Message)
		return guardError(v)
	}
	return nil
}

func (c *Controller) checkGuardPolicyUpdate(profile string, r domain.Run, deadline time.Time, policy domain.RunPolicy, stopNow bool) error {
	g := c.agentGuard()
	if !g.Configured() {
		return nil
	}
	if guardAutoRenewForbidden(g) && policy.AutoRenew {
		v := domain.GuardViolation{
			Code:    "GUARD_AUTO_RENEW_FORBIDDEN",
			Message: "全局硬护栏 agent_guard.allow_auto_renew=false 禁止开启自动续期",
		}
		c.Audit("guard.rejected", profile, string(r.InstanceID), "", r.ID, v.Code+": "+v.Message)
		return guardError(v)
	}
	if !stopNow {
		if maxDur, ok := guardMaxRuntime(g); ok && !deadline.IsZero() {
			total := deadline.Sub(r.CreatedAt)
			if total > maxDur && (r.Deadline.IsZero() || deadline.After(r.Deadline)) {
				v := domain.GuardViolation{
					Code:    "GUARD_RUNTIME_LIMIT_EXCEEDED",
					Message: fmt.Sprintf("调整后的总运行时限 %s 超过全局硬护栏 agent_guard.max_runtime (%s)", total.Round(time.Second), g.MaxRuntime),
				}
				c.Audit("guard.rejected", profile, string(r.InstanceID), "", r.ID, v.Code+": "+v.Message)
				return guardError(v)
			}
		}
	}
	return nil
}

func (c *Controller) checkGuardRenew(profile string, r domain.Run, newExpiry time.Time, add time.Duration) error {
	g := c.agentGuard()
	if !g.Configured() {
		return nil
	}
	if maxDur, ok := guardMaxRuntime(g); ok {
		if add > maxDur || (!r.CreatedAt.IsZero() && newExpiry.Sub(r.CreatedAt) > maxDur) {
			v := domain.GuardViolation{
				Code:    "GUARD_RUNTIME_LIMIT_EXCEEDED",
				Message: fmt.Sprintf("续期后的运行时长超过全局硬护栏 agent_guard.max_runtime (%s)", g.MaxRuntime),
			}
			c.Audit("guard.rejected", profile, string(r.InstanceID), "", r.ID, v.Code+": "+v.Message)
			return guardError(v)
		}
	}
	return nil
}
