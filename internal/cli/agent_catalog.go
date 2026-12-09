package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type commandSafety struct {
	Mutating            bool `json:"mutating"`
	CostBearing         bool `json:"cost_bearing"`
	Destructive         bool `json:"destructive"`
	SupportsDryRun      bool `json:"supports_dry_run"`
	SupportsIdempotency bool `json:"supports_idempotency"`
	RequiresConfirm     bool `json:"requires_confirm"`
}

type agentFlagSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     string `json:"default,omitempty"`
	Shorthand   string `json:"shorthand,omitempty"`
}

type agentCommandEntry struct {
	Path     string          `json:"path"`
	Category string          `json:"category"`
	Usage    string          `json:"usage"`
	Summary  string          `json:"summary"`
	Safety   commandSafety   `json:"safety"`
	KeyFlags []agentFlagSpec `json:"key_flags,omitempty"`
	Example  string          `json:"example,omitempty"`
	Notes    string          `json:"notes,omitempty"`
}

type agentHelpCatalog struct {
	SchemaVersion int                 `json:"schema_version"`
	CLI           string              `json:"cli"`
	Version       string              `json:"version"`
	GlobalFlags   []agentFlagSpec     `json:"global_flags"`
	Conventions   []string            `json:"conventions"`
	Commands      []agentCommandEntry `json:"commands"`
}

type curatedCommand struct {
	path     string
	category string
	keyFlags []string
	example  string
	notes    string
}

var curatedAgentCommands = []curatedCommand{
	// auth
	{path: "bupt auth status", category: "auth", example: "bupt auth status --json"},
	{path: "bupt login", category: "auth", keyFlags: []string{"agent", "open", "qr-file"}, example: "bupt login --agent", notes: "返回当前扫码阶段和私有 qr_file；不要向终端输出原始登录 URL"},
	{path: "bupt auth poll", category: "auth", keyFlags: []string{"agent", "wait-change", "open", "qr-file"}, example: "bupt auth poll --agent --wait-change 15s", notes: "仅当 stage=complete 且 state=authenticated 时登录完成"},
	{path: "bupt auth confirm", category: "auth", keyFlags: []string{"take-over"}, example: "bupt auth confirm --take-over --json", notes: "接管已有 WebVPN 会话前必须征得用户同意"},
	{path: "bupt logout", category: "auth", keyFlags: []string{"force"}, example: "bupt logout --json"},
	{path: "bupt doctor", category: "auth", keyFlags: []string{"report", "offline"}, example: "bupt doctor --json"},

	// billing & quota
	{path: "bupt usage", category: "billing", keyFlags: []string{"days"}, example: "bupt usage --days 7 --json"},
	{path: "bupt api usage", category: "billing", keyFlags: []string{"days", "cached", "refresh"}, example: "bupt api usage --days 7 --json"},
	{path: "bupt compute usage", category: "billing", keyFlags: []string{"page", "limit"}, example: "bupt compute usage --json"},
	{path: "bupt compute quota", category: "billing", example: "bupt compute quota --json"},

	// api
	{path: "bupt api model ls", category: "api", keyFlags: []string{"cached", "refresh"}, example: "bupt api model ls --json"},
	{path: "bupt api model show", category: "api", keyFlags: []string{"cached", "refresh"}, example: "bupt api model show MODEL_ID --json"},
	{path: "bupt api model example", category: "api", keyFlags: []string{"format", "cached", "text", "max-tokens"}, example: "bupt api model example MODEL_ID --format python"},
	{path: "bupt api model invoke", category: "api", keyFlags: []string{"key", "text", "query", "document", "max-tokens", "sample", "resend-after"}, example: "bupt api model invoke MODEL_ID --key KEY_ID --text '你好' --dry-run --json", notes: "先查单价并用 --dry-run 预览，经用户确认后再发；遇 MODEL_RESULT_UNKNOWN 先查 bupt api usage"},
	{path: "bupt api key ls", category: "api", keyFlags: []string{"cached", "refresh"}, example: "bupt api key ls --json"},
	{path: "bupt api key create", category: "api", keyFlags: []string{"model"}, example: "bupt api key create my-key --model MODEL_ID --json"},

	// catalog & pricing
	{path: "bupt compute catalog ls", category: "catalog", keyFlags: []string{"group-id", "cached"}, example: "bupt compute catalog ls --json"},
	{path: "bupt compute catalog show", category: "catalog", example: "bupt compute catalog show SPEC --json"},
	{path: "bupt compute catalog estimate", category: "catalog", keyFlags: []string{"spec", "preset", "cpu", "memory", "gpu", "disk"}, example: "bupt compute catalog estimate --spec SPEC --gpu 100 --json"},

	// instance lifecycle
	{path: "bupt compute instance ls", category: "instance", keyFlags: []string{"state", "cached", "filter"}, example: "bupt compute instance ls --json"},
	{path: "bupt compute instance show", category: "instance", example: "bupt compute instance show INSTANCE --json"},
	{path: "bupt compute instance create", category: "instance", keyFlags: []string{"spec", "preset", "cpu", "memory", "gpu", "disk", "max-runtime", "cleanup", "max-points-per-day", "allocate-only", "wait"}, example: "bupt compute instance create demo --spec SPEC --gpu 100 --max-runtime 2h --dry-run --json", notes: "必须先用相同参数加 --dry-run 估价并告知用户日价、时限和清理策略，确认后再携带 --max-points-per-day 提交"},
	{path: "bupt compute instance wait", category: "instance", keyFlags: []string{"operation", "state", "node"}, example: "bupt compute instance wait --operation OP_ID --json"},
	{path: "bupt compute instance start", category: "instance", keyFlags: []string{"max-runtime", "cleanup", "wait"}, example: "bupt compute instance start INSTANCE --max-runtime 2h --dry-run --json"},
	{path: "bupt compute instance restore", category: "instance", keyFlags: []string{"max-runtime", "cleanup", "max-points-per-day", "wait"}, example: "bupt compute instance restore INSTANCE --max-runtime 2h --dry-run --json", notes: "恢复算力前必须先 --dry-run 报价确认，再传 --max-points-per-day"},
	{path: "bupt compute instance stop", category: "instance", keyFlags: []string{"force", "wait"}, example: "bupt compute instance stop INSTANCE --wait --json"},
	{path: "bupt compute instance release", category: "instance", keyFlags: []string{"wait"}, example: "bupt compute instance release INSTANCE --wait --json", notes: "停机后归还算力；若需保留权重请先确认已写入持久存储或已下载验证"},
	{path: "bupt compute instance delete", category: "instance", keyFlags: []string{"confirm", "wait"}, example: "bupt compute instance delete INSTANCE --confirm INSTANCE_ID --dry-run --json", notes: "永久删除实例和本地磁盘，不可恢复，必须向用户二次确认"},

	// jobs
	{path: "bupt compute job run", category: "job", keyFlags: []string{"instance", "spec", "preset", "gpu", "max-runtime", "cleanup", "max-points-per-day", "workdir", "detach"}, example: "bupt compute job run --instance NAME --detach --output id -- python train.py", notes: "先用 --dry-run 预览；长任务建议 --detach --output id 并保存作业 ID"},
	{path: "bupt compute job ls", category: "job", keyFlags: []string{"state"}, example: "bupt compute job ls --json"},
	{path: "bupt compute job show", category: "job", example: "bupt compute job show JOB_ID --json"},
	{path: "bupt compute job logs", category: "job", keyFlags: []string{"follow", "stream"}, example: "bupt compute job logs JOB_ID --stream combined"},
	{path: "bupt compute job wait", category: "job", example: "bupt compute job wait JOB_ID --json"},
	{path: "bupt compute job cancel", category: "job", example: "bupt compute job cancel JOB_ID --json"},

	// files & remote exec
	{path: "bupt exec", category: "files", keyFlags: []string{"node"}, example: "bupt exec INSTANCE -- nvidia-smi"},
	{path: "bupt cp", category: "files", keyFlags: []string{"recursive", "overwrite", "node"}, example: "bupt cp ./train.py INSTANCE:~/train.py"},
	{path: "bupt compute storage stores", category: "files", example: "bupt compute storage stores --json"},
	{path: "bupt compute storage ls", category: "files", keyFlags: []string{"store", "group-id"}, example: "bupt compute storage ls --json"},
	{path: "bupt compute storage push", category: "files", keyFlags: []string{"store", "overwrite", "resume"}, example: "bupt compute storage push ./data.tar.gz /data.tar.gz --json"},
	{path: "bupt compute storage pull", category: "files", keyFlags: []string{"store", "overwrite"}, example: "bupt compute storage pull /checkpoints/best.pt ./best.pt --json"},

	// config & guardrails
	{path: "bupt config explain", category: "config", example: "bupt config explain --json"},
	{path: "bupt config set", category: "config", keyFlags: []string{"project"}, example: "bupt config set agent_guard.max_points_per_day 20 --json"},
	{path: "bupt agent reload", category: "config", example: "bupt agent reload --json", notes: "修改 ~/.bupt/config.toml（如 agent_guard）后通知控制器热加载"},
	{path: "bupt skill install", category: "config", keyFlags: []string{"claude", "codex", "agents", "all", "project", "global", "dir", "force"}, example: "bupt skill install --claude --codex"},
	{path: "bupt skill print", category: "config", keyFlags: []string{"format"}, example: "bupt skill print --format skill"},
	{path: "bupt mcp", category: "config", keyFlags: []string{"read-only", "list-tools"}, example: "bupt mcp --read-only", notes: "stdio MCP Server，供 Cursor / Cherry Studio / Claude Desktop 接入"},
}

var explicitCommandSafety = map[string]commandSafety{
	// Auth
	"bupt login":        {Mutating: true, SupportsDryRun: true},
	"bupt auth poll":    {Mutating: true, SupportsDryRun: true},
	"bupt auth confirm": {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},
	"bupt auth refresh": {Mutating: true, SupportsDryRun: true},
	"bupt auth access":  {Mutating: true, SupportsDryRun: true},
	"bupt auth setup":   {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},
	"bupt auth device":  {Mutating: true, SupportsDryRun: true},
	"bupt logout":       {Mutating: true, SupportsDryRun: true},

	// API
	"bupt api model invoke": {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt api key create":   {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt api key enable":   {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt api key disable":  {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt api key delete":   {Mutating: true, Destructive: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt api key export":   {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},
	"bupt agreement accept": {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},

	// Compute instance
	"bupt compute instance create":       {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance clone":        {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance restore":      {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance start":        {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance restart":      {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt compute instance adopt":        {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt compute instance resize":       {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance stop":         {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt compute instance release":      {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance delete":       {Mutating: true, Destructive: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute instance cancel-queue": {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt compute instance prepare-ssh":  {Mutating: true, SupportsDryRun: true},

	// Jobs & leases
	"bupt compute job run":      {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute job cancel":   {Mutating: true, SupportsDryRun: true, SupportsIdempotency: true},
	"bupt compute job update":   {Mutating: true, SupportsDryRun: true},
	"bupt compute lease set":    {Mutating: true, SupportsDryRun: true},
	"bupt compute lease renew":  {Mutating: true, CostBearing: true, SupportsDryRun: true, SupportsIdempotency: true, RequiresConfirm: true},
	"bupt compute quota request": {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},

	// Files & remote execution
	"bupt exec":                 {Mutating: true, SupportsDryRun: true},
	"bupt ssh":                  {Mutating: true, SupportsDryRun: true},
	"bupt cp":                   {Mutating: true, SupportsDryRun: true},
	"bupt compute storage push": {Mutating: true, SupportsDryRun: true},
	"bupt compute storage pull": {Mutating: true, SupportsDryRun: true},
	"bupt compute storage mkdir":  {Mutating: true, SupportsDryRun: true},
	"bupt compute storage rename": {Mutating: true, SupportsDryRun: true},
	"bupt compute storage rm":     {Mutating: true, Destructive: true, SupportsDryRun: true, RequiresConfirm: true},

	// Config & controller
	"bupt config set":   {Mutating: true, SupportsDryRun: true},
	"bupt config unset": {Mutating: true, SupportsDryRun: true},
	"bupt agent reload": {Mutating: true, SupportsDryRun: true},
	"bupt agent stop":   {Mutating: true, SupportsDryRun: true, RequiresConfirm: true},
	"bupt skill install": {Mutating: true, SupportsDryRun: true},
}

func safetyForCommand(path string) commandSafety {
	if s, ok := explicitCommandSafety[path]; ok {
		return s
	}
	// Heuristic fallback for advanced subcommands not explicitly listed above.
	fields := strings.Fields(path)
	if len(fields) == 0 {
		return commandSafety{}
	}
	leaf := fields[len(fields)-1]
	switch leaf {
	case "delete", "rm", "revoke", "reject":
		return commandSafety{Mutating: true, Destructive: true, SupportsDryRun: true, RequiresConfirm: true}
	case "create", "set", "unset", "update", "add", "import", "generate", "install", "approve", "renew", "restore", "cancel", "stop", "release", "start", "restart", "rename", "mkdir", "push":
		return commandSafety{Mutating: true, SupportsDryRun: true}
	}
	return commandSafety{}
}

func curatedSpecForPath(path string) (curatedCommand, bool) {
	for _, item := range curatedAgentCommands {
		if item.path == path {
			return item, true
		}
	}
	return curatedCommand{}, false
}

func flagSpecFromPflag(f *pflag.Flag) agentFlagSpec {
	return agentFlagSpec{
		Name:        f.Name,
		Type:        f.Value.Type(),
		Description: f.Usage,
		Default:     f.DefValue,
		Shorthand:   f.Shorthand,
	}
}

func buildAgentHelpCatalog(root *cobra.Command) agentHelpCatalog {
	globalOrder := []string{"json", "output", "dry-run", "idempotency-key", "profile", "timeout", "non-interactive"}
	var globals []agentFlagSpec
	for _, name := range globalOrder {
		if f := root.PersistentFlags().Lookup(name); f != nil && !f.Hidden {
			globals = append(globals, flagSpecFromPflag(f))
		}
	}

	entries := make([]agentCommandEntry, 0, len(curatedAgentCommands))
	for _, spec := range curatedAgentCommands {
		args := strings.Fields(strings.TrimPrefix(spec.path, root.Name()+" "))
		cmd, remaining, err := root.Find(args)
		if err != nil || len(remaining) > 0 || cmd == root {
			continue
		}
		var keyFlags []agentFlagSpec
		for _, flagName := range spec.keyFlags {
			if f := cmd.Flags().Lookup(flagName); f != nil && !f.Hidden {
				keyFlags = append(keyFlags, flagSpecFromPflag(f))
			} else if f := root.PersistentFlags().Lookup(flagName); f != nil && !f.Hidden {
				keyFlags = append(keyFlags, flagSpecFromPflag(f))
			}
		}
		entries = append(entries, agentCommandEntry{
			Path:     cmd.CommandPath(),
			Category: spec.category,
			Usage:    cmd.UseLine(),
			Summary:  cmd.Short,
			Safety:   safetyForCommand(cmd.CommandPath()),
			KeyFlags: keyFlags,
			Example:  spec.example,
			Notes:    spec.notes,
		})
	}

	return agentHelpCatalog{
		SchemaVersion: 1,
		CLI:           root.Name(),
		Version:       root.Version,
		GlobalFlags:   globals,
		Conventions: []string{
			"优先使用 --json（或 --output id）获取结构化输出；全程保持同一 controller 与 profile。",
			"扫码登录：先运行 bupt login --agent 获取 qr_file 展示给用户，再运行 bupt auth poll --agent --wait-change 15s 等待变化；仅当 stage=complete 且 state=authenticated 时继续。",
			"所有 safety.cost_bearing=true 或 safety.requires_confirm=true 的命令，先带相同参数执行 --dry-run 预览并向用户确认报价、时限和清理策略后再提交。",
			"若 ~/.bupt/config.toml 配置了 [agent_guard]，控制器会对所有非 dry-run 算力提交强制执行日价、运行时限和自动续期上限。",
			"长任务使用 bupt compute job run --detach --output id 保存回执 ID；遇 SUBMISSION_UNKNOWN 沿用原参数和 --idempotency-key 重试。",
		},
		Commands: entries,
	}
}

func writeAgentHelpTable(w io.Writer, catalog agentHelpCatalog) error {
	fmt.Fprintf(w, "%s Agent 命令目录 (schema v%d, version %s)\n", catalog.CLI, catalog.SchemaVersion, catalog.Version)
	out := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(out, "分类\t命令\t标签\t说明")
	for _, entry := range catalog.Commands {
		var tags []string
		if !entry.Safety.Mutating {
			tags = append(tags, "read-only")
		} else {
			tags = append(tags, "mutating")
		}
		if entry.Safety.CostBearing {
			tags = append(tags, "cost")
		}
		if entry.Safety.Destructive {
			tags = append(tags, "destructive")
		}
		if entry.Safety.RequiresConfirm {
			tags = append(tags, "confirm")
		}
		if entry.Safety.SupportsDryRun {
			tags = append(tags, "dry-run")
		}
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", entry.Category, entry.Path, strings.Join(tags, ","), entry.Summary)
	}
	return out.Flush()
}

func writeAgentHelpJSON(w io.Writer, catalog agentHelpCatalog) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(catalog)
}
