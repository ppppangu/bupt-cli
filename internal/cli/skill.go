package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"bupt.local/cli/internal/domain"
	"github.com/spf13/cobra"
)

const (
	skillBlockStart = "<!-- bupt:skill:start -->"
	skillBlockEnd   = "<!-- bupt:skill:end -->"
	skillFileMarker = "<!-- bupt:skill:managed -->"
)

func renderSkillBody(version string) string {
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = "dev"
	}
	return fmt.Sprintf(`## 使用北邮算力平台（bupt %s）

- **环境与发现**：如环境尚未安装 `+"`bupt`"+`，先提示用户安装（或经用户同意后运行官方安装器并执行 `+"`bupt init`"+`）。优先运行 `+"`bupt help --agent`"+` 一次读取精简命令目录、关键参数与安全标签（`+"`cost_bearing`"+`、`+"`requires_confirm`"+`、`+"`destructive`"+`）；查看单命令完整参数用 `+"`bupt help <子命令> --json`"+`。全程保持同一 controller 与 profile。
- **结构化输出**：读查询和自动化步骤优先加 `+"`--json`"+`（或 `+"`--output id`"+`）；非交互场景不要调用 `+"`bupt tui`"+`。
- **扫码登录（低轮次）**：
  1. 先运行 `+"`bupt login --agent`"+` 获取当前阶段与私有二维码路径 `+"`qr_file`"+`（切勿打印或外传原始登录 URL）。
  2. 将 `+"`qr_file`"+` 展示给用户扫码（桌面可用 `+"`--open`"+`；纯终端无法看图时运行 `+"`bupt auth poll --agent --output table`"+` 打印字符码）。
  3. 随后运行 `+"`bupt auth poll --agent --wait-change 15s`"+` 短时等待阶段切换或新二维码（有变化立即返回，超时返回当前态），避免高频空轮询。
  4. **仅当同时出现 `+"`stage=complete`"+` 且 `+"`state=authenticated`"+` 时才视为登录完成**；若返回 `+"`AUTH_CONFIRM_REQUIRED`"+`（需接管已有 WebVPN 会话），必须先征得用户同意再运行 `+"`bupt auth confirm --take-over --json`"+`。
- **费用与破坏性操作确认**：
  - 所有 `+"`cost_bearing=true`"+` 操作（创建实例、恢复算力、启动/克隆/扩容实例、新建实例跑作业、模型计费调用）执行前，**必须先用相同参数加 `+"`--dry-run --json`"+` 预览**。
  - 将模板规格、学校日价（`+"`points_per_day`"+`）、运行时限（`+"`max_runtime`"+`）、清理策略（`+"`cleanup`"+`）以及硬护栏校验结果（`+"`guard`"+`）发给用户，等用户明确同意后再按授权日价携带 `+"`--max-points-per-day RATE`"+` 提交。
  - 若 `+"`~/.bupt/config.toml`"+` 配置了 `+"`[agent_guard]`"+`（`+"`max_points_per_day`"+` / `+"`max_runtime`"+` / `+"`allow_auto_renew`"+`），控制器会对所有非 `+"`--dry-run`"+` 算力提交强制兜底拦截；不得尝试绕过，如确实超出上限请向用户说明由其本人调整后执行 `+"`bupt agent reload`"+`。
  - 调用大模型前先用 `+"`bupt api model show MODEL_ID --json`"+` 查单价并用 `+"`bupt api model invoke ... --dry-run --json`"+` 预览输入，经用户确认后再发送。
  - 删除实例（`+"`compute instance delete`"+`）、删除 Key 或删除存储文件等 `+"`destructive=true`"+` 操作不可恢复，必须向用户二次确认目标 ID。
- **长耗时作业与权重保全**：
  - 长任务优先使用 `+"`bupt compute job run --instance NAME --detach --output id -- COMMAND`"+`，妥善保存实例名、操作 ID 和作业 ID；断线后使用 `+"`bupt compute job show / logs / wait`"+` 续查。
  - 训练前先明确权重保存方案：若到期/结束后会自动释放（`+"`cleanup=release`"+`），需写入持久存储（`+"`bupt compute storage`"+`），或先与用户约定 `+"`--cleanup none`"+` 并在手动下载验证后再执行 `+"`stop`"+` 与 `+"`release`"+`。
- **断线与幂等恢复**：
  - 遇 `+"`SUBMISSION_UNKNOWN`"+` 时沿用原参数、费用授权与 `+"`--idempotency-key`"+` 重试，切勿盲目换新 key 重复下单。
  - 遇 `+"`MODEL_RESULT_UNKNOWN`"+` 时先查 `+"`bupt api usage --json`"+`，再由用户决定是否带 `+"`--resend-after`"+` 重发。
`, ver)
}

func renderSkillMarkdown(version string) string {
	return "---\n" +
		"name: bupt\n" +
		"description: Operate the BUPT compute and model API platform safely via the bupt CLI (QR login, GPU instances, managed jobs, storage, billing, and hard budget guardrails).\n" +
		"---\n\n" +
		skillFileMarker + "\n\n" +
		renderSkillBody(version)
}

func renderAgentsBlock(version string) string {
	return skillBlockStart + "\n" + strings.TrimRight(renderSkillBody(version), "\n") + "\n" + skillBlockEnd + "\n"
}

type skillInstallResult struct {
	Target string `json:"target"`
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Action string `json:"action"`
	DryRun bool   `json:"dry_run,omitempty"`
}

func (a *app) skillCommands() *cobra.Command {
	g := &cobra.Command{
		Use:         "skill",
		Short:       "安装或导出官方 AI Agent Skill 与操作约定",
		Annotations: map[string]string{"skip_config": "true"},
	}

	printCmd := &cobra.Command{
		Use:         "print",
		Short:       "打印内置的官方 AI Agent Skill 或 AGENTS.md 模板",
		Args:        exactArgs(0),
		Annotations: map[string]string{"skip_config": "true"},
	}
	format := printCmd.Flags().String("format", "skill", "输出模板格式：skill（SKILL.md）或 agents（AGENTS.md 托管块）")
	completeValues(printCmd, "format", "skill", "agents")
	printCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		var content string
		switch *format {
		case "skill":
			content = renderSkillMarkdown(a.root.Version)
		case "agents":
			content = renderAgentsBlock(a.root.Version)
		default:
			return usage("--format 支持 skill 或 agents")
		}
		if a.json || a.jsonl {
			return a.emit(map[string]any{"format": *format, "version": a.root.Version, "content": content})
		}
		_, err := fmt.Fprint(cmd.OutOrStdout(), content)
		return err
	}

	installCmd := &cobra.Command{
		Use:         "install",
		Short:       "一键安装或更新 Claude Code / Codex / Agent Skills 模板（默认仅安装到当前项目目录）",
		Args:        exactArgs(0),
		Annotations: map[string]string{"skip_config": "true"},
	}
	f := installCmd.Flags()
	claude := f.Bool("claude", false, "安装 Claude Code Skill（.claude/skills/bupt/SKILL.md 或 ~/.claude/skills/bupt/SKILL.md）")
	codex := f.Bool("codex", false, "幂等追加/更新 Codex/通用 AGENTS.md 托管块（AGENTS.md 或 ~/.codex/AGENTS.md）")
	agents := f.Bool("agents", false, "安装通用 Agent Skills 标准文件（.agents/skills/bupt/SKILL.md 或 ~/.agents/skills/bupt/SKILL.md）")
	allTargets := f.Bool("all", false, "同时安装 --claude、--codex 与 --agents")
	projectOnly := f.Bool("project", false, "仅安装到项目目录（默认行为）")
	global := f.Bool("global", false, "安装到用户主目录，对所有项目生效")
	dir := f.String("dir", "", "指定项目根目录（默认使用当前工作目录）")
	force := f.Bool("force", false, "覆盖非 bupt 托管的已有 SKILL.md 文件")
	installCmd.MarkFlagsMutuallyExclusive("global", "project")
	installCmd.MarkFlagsMutuallyExclusive("global", "dir")
	installCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		useClaude := *claude || *allTargets
		useCodex := *codex || *allTargets
		useAgents := *agents || *allTargets
		if !useClaude && !useCodex && !useAgents {
			return usage("请至少选择一个安装目标：--claude、--codex、--agents 或 --all")
		}
		_ = projectOnly

		scope := "project"
		baseDir := *dir
		if *global {
			scope = "global"
			home := a.options.ConfigOptions.HomeDir
			if home == "" {
				var err error
				home, err = os.UserHomeDir()
				if err != nil {
					return err
				}
			}
			baseDir = home
		} else {
			if baseDir == "" {
				baseDir = a.options.ConfigOptions.WorkDir
			}
			if baseDir == "" {
				var err error
				baseDir, err = os.Getwd()
				if err != nil {
					return err
				}
			}
		}
		absBase, err := filepath.Abs(baseDir)
		if err != nil {
			return err
		}

		skillMD := renderSkillMarkdown(a.root.Version)
		agentsBlock := renderAgentsBlock(a.root.Version)

		var results []skillInstallResult
		if useClaude {
			dest := filepath.Join(absBase, ".claude", "skills", "bupt", "SKILL.md")
			action, err := installManagedSkillFile(dest, skillMD, *force, a.dryRun)
			if err != nil {
				return err
			}
			results = append(results, skillInstallResult{Target: "claude", Scope: scope, Path: dest, Action: action, DryRun: a.dryRun})
		}
		if useCodex {
			dest := filepath.Join(absBase, "AGENTS.md")
			if *global {
				dest = filepath.Join(absBase, ".codex", "AGENTS.md")
			}
			action, err := installManagedAgentsBlock(dest, agentsBlock, a.dryRun)
			if err != nil {
				return err
			}
			results = append(results, skillInstallResult{Target: "codex", Scope: scope, Path: dest, Action: action, DryRun: a.dryRun})
		}
		if useAgents {
			dest := filepath.Join(absBase, ".agents", "skills", "bupt", "SKILL.md")
			action, err := installManagedSkillFile(dest, skillMD, *force, a.dryRun)
			if err != nil {
				return err
			}
			results = append(results, skillInstallResult{Target: "agents", Scope: scope, Path: dest, Action: action, DryRun: a.dryRun})
		}

		if a.json || a.jsonl {
			return a.emit(map[string]any{"scope": scope, "version": a.root.Version, "dry_run": a.dryRun, "installed": results})
		}
		out := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		fmt.Fprintln(out, "目标\t范围\t操作\t路径")
		for _, r := range results {
			action := r.Action
			if r.DryRun {
				action = "dry-run:" + action
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", r.Target, r.Scope, action, r.Path)
		}
		return out.Flush()
	}

	g.AddCommand(installCmd, printCmd)
	return g
}

func checkRegularOrMissing(path string) (exists bool, existing []byte, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil, nil
		}
		return false, nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true, nil, domain.E("UNSAFE_PATH", "拒绝写入符号链接路径："+path)
	}
	if !info.Mode().IsRegular() {
		return true, nil, domain.E("UNSAFE_PATH", "目标路径不是普通文件："+path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return true, nil, err
	}
	return true, data, nil
}

func atomicWriteSkillFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".bupt-skill-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func installManagedSkillFile(path, content string, force, dryRun bool) (string, error) {
	exists, existing, err := checkRegularOrMissing(path)
	if err != nil {
		return "", err
	}
	if exists {
		if string(existing) == content {
			return "unchanged", nil
		}
		if !force && !strings.Contains(string(existing), skillFileMarker) {
			return "", &domain.Error{
				Code:    "SKILL_FILE_EXISTS",
				Message: "目标文件已存在且不是 bupt 托管的 Skill 文件：" + path,
				Hint:    "确认可覆盖后增加 --force 重新运行",
			}
		}
		if dryRun {
			return "update", nil
		}
		if err := atomicWriteSkillFile(path, []byte(content)); err != nil {
			return "", err
		}
		return "updated", nil
	}
	if dryRun {
		return "create", nil
	}
	if err := atomicWriteSkillFile(path, []byte(content)); err != nil {
		return "", err
	}
	return "created", nil
}

func mergeManagedBlock(existing, block string) (string, string, error) {
	startIdx := strings.Index(existing, skillBlockStart)
	endIdx := strings.Index(existing, skillBlockEnd)
	if startIdx == -1 && endIdx == -1 {
		trimmed := strings.TrimRight(existing, "\r\n")
		var merged string
		if trimmed == "" {
			merged = block
		} else {
			merged = trimmed + "\n\n" + block
		}
		if merged == existing {
			return merged, "unchanged", nil
		}
		return merged, "updated", nil
	}
	if startIdx == -1 || endIdx == -1 || endIdx < startIdx || strings.Count(existing, skillBlockStart) != 1 || strings.Count(existing, skillBlockEnd) != 1 {
		return "", "", domain.E("SKILL_MARKER_CORRUPT", "AGENTS.md 中的 bupt 托管标记块不完整，请手动检查 "+skillBlockStart+" 与 "+skillBlockEnd)
	}
	afterEnd := endIdx + len(skillBlockEnd)
	if afterEnd < len(existing) && existing[afterEnd] == '\r' {
		afterEnd++
	}
	if afterEnd < len(existing) && existing[afterEnd] == '\n' {
		afterEnd++
	}
	merged := existing[:startIdx] + block + existing[afterEnd:]
	if merged == existing {
		return merged, "unchanged", nil
	}
	return merged, "updated", nil
}

func installManagedAgentsBlock(path, block string, dryRun bool) (string, error) {
	exists, existing, err := checkRegularOrMissing(path)
	if err != nil {
		return "", err
	}
	if !exists {
		if dryRun {
			return "create", nil
		}
		if err := atomicWriteSkillFile(path, []byte(block)); err != nil {
			return "", err
		}
		return "created", nil
	}
	merged, action, err := mergeManagedBlock(string(existing), block)
	if err != nil {
		return "", err
	}
	if action == "unchanged" {
		return "unchanged", nil
	}
	if dryRun {
		return "update", nil
	}
	if err := atomicWriteSkillFile(path, []byte(merged)); err != nil {
		return "", err
	}
	return "updated", nil
}
