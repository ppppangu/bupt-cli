package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bupt.local/cli/internal/client"
	"bupt.local/cli/internal/domain"
	"github.com/google/uuid"
)

const (
	defaultLogMaxBytes = 32 * 1024
	hardLogMaxBytes    = 256 * 1024
)

func (s *Server) backend() (Backend, error) {
	if s.opts.Backend == nil {
		return nil, domain.E("CONTROLLER_UNAVAILABLE", "controller transport is not configured")
	}
	return s.opts.Backend()
}

func (s *Server) callRPC(ctx context.Context, method string, params any, out any) error {
	b, err := s.backend()
	if err != nil {
		return err
	}
	return b.Call(ctx, method, params, out)
}

func (s *Server) defineTools() []Tool {
	return []Tool{
		{
			Name:        "bupt_auth_status",
			Description: "检查北邮 WebVPN 网关与算力平台当前登录状态（不暴露凭据）。",
			InputSchema: objectSchema(nil, nil),
			Annotations: ToolAnnotations{Title: "Check BUPT Auth Status", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, _ map[string]any) (any, error) {
				var out any
				err := s.callRPC(ctx, "auth.status", map[string]any{}, &out)
				return out, err
			},
		},
		{
			Name:        "bupt_list_models",
			Description: "列出北邮大模型 API 平台可见模型、能力、上下文长度、单价与健康状态。",
			InputSchema: objectSchema(map[string]any{
				"cached":  prop("boolean", "是否仅读取控制器本地缓存快照"),
				"refresh": prop("boolean", "是否强制刷新模型列表"),
			}, nil),
			Annotations: ToolAnnotations{Title: "List Campus Models", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				cached := argBool(args, "cached", false)
				refresh := argBool(args, "refresh", false)
				if cached && refresh {
					return nil, domain.E("INVALID_INPUT", "cached 和 refresh 不能同时为 true")
				}
				var page domain.PortalPage
				if err := s.callRPC(ctx, "portal.read", map[string]any{"section": "model", "cached": cached, "refresh": refresh}, &page); err != nil {
					return nil, err
				}
				return page, nil
			},
		},
		{
			Name:        "bupt_get_usage",
			Description: "查询账户余额、最近 N 天大模型 API 消费与裸算力账单明细（1~30 天，默认 7 天）。",
			InputSchema: objectSchema(map[string]any{
				"days": propInt("统计最近天数（1 到 30，默认 7）", 1, 30),
			}, nil),
			Annotations: ToolAnnotations{Title: "Get Balance and Usage", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				days := argInt(args, "days", 7)
				if days < 1 || days > 30 {
					return nil, domain.E("INVALID_INPUT", "days 必须在 1 到 30 之间")
				}
				window := client.SchoolUsageWindow(time.Now(), days)
				rows, err := client.ReadUsage(ctx, s.callRPC, window)
				if err != nil {
					return nil, err
				}
				return map[string]any{"window": window, "api": rows[0], "compute": rows[1]}, nil
			},
		},
		{
			Name:        "bupt_list_catalog",
			Description: "查询可用裸算力资源池、模板规格以及个人配额。",
			InputSchema: objectSchema(map[string]any{
				"cached": prop("boolean", "是否读取控制器缓存目录"),
			}, nil),
			Annotations: ToolAnnotations{Title: "List Compute Catalog and Quota", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				cached := argBool(args, "cached", false)
				var report domain.ResourceOverview
				if err := s.callRPC(ctx, "resources.overview", map[string]any{"cached": cached}, &report); err != nil {
					return nil, err
				}
				var quota map[string]any
				_ = s.callRPC(ctx, "quota.get", map[string]any{}, &quota)
				return map[string]any{
					"pools":       report.Pools,
					"source":      report.CatalogSource,
					"observed_at": report.CatalogAt,
					"warnings":    report.Warnings,
					"capacity":    domain.CapacityFromQuota(quota),
				}, nil
			},
		},
		{
			Name:        "bupt_estimate_instance",
			Description: "在不分配资源的前提下估算指定模板/预设及硬件配置（GPU/CPU/内存/磁盘）的学校积分日价。",
			InputSchema: objectSchema(map[string]any{
				"spec":   prop("string", "模板 ID 或精确 NAME[@VERSION]"),
				"preset": prop("string", "已保存的预设名称"),
				"cpu":    prop("string", "CPU 核数，如 4"),
				"memory": prop("string", "内存大小，如 16GiB"),
				"gpu":    prop("string", "GPU 数量（按模板单位，如 100 表示 1 卡）"),
				"disk":   prop("string", "磁盘大小，如 50GiB"),
			}, nil),
			Annotations: ToolAnnotations{Title: "Estimate Compute Price", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				p := buildResourceArgs(args)
				if _, ok := p["spec_id"]; !ok && argString(args, "preset") == "" {
					return nil, domain.E("SPEC_REQUIRED", "请提供 spec 或 preset")
				}
				var out any
				err := s.callRPC(ctx, "spec.estimate", p, &out)
				return out, err
			},
		},
		{
			Name:        "bupt_list_instances",
			Description: "列出当前账号下的算力实例状态、资源配置、到期时间与 SSH 就绪态。",
			InputSchema: objectSchema(map[string]any{
				"state":  prop("string", "可选状态筛选，如 running、stopped"),
				"cached": prop("boolean", "是否读取上次观测到的缓存快照"),
			}, nil),
			Annotations: ToolAnnotations{Title: "List Compute Instances", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				p := map[string]any{"cached": argBool(args, "cached", false)}
				if st := argString(args, "state"); st != "" {
					p["state"] = st
				}
				var out any
				err := s.callRPC(ctx, "instance.list", p, &out)
				return out, err
			},
		},
		{
			Name:        "bupt_create_instance",
			Description: "创建算力实例（默认 dry_run=true 仅估价并校验硬护栏）。必须先将报价、时限、清理策略告知用户获批，再传 dry_run=false 与 max_points_per_day 提交。",
			InputSchema: objectSchema(map[string]any{
				"name":               prop("string", "新实例名称（必填）"),
				"spec":               prop("string", "模板 ID 或精确 NAME[@VERSION]"),
				"preset":             prop("string", "已保存的预设名称"),
				"cpu":                prop("string", "CPU 配置"),
				"memory":             prop("string", "内存配置，如 16GiB"),
				"gpu":                prop("string", "GPU 配置"),
				"disk":               prop("string", "磁盘配置，如 50GiB"),
				"max_runtime":        prop("string", "有限运行时限，如 2h（必填）"),
				"cleanup":            propEnum("到期清理策略（默认 release）", []string{"release", "stop", "none"}),
				"allocate_only":      prop("boolean", "是否仅申请/分配而不启动"),
				"max_points_per_day": prop("string", "用户批准的积分日价上限（dry_run=false 时必填）"),
				"dry_run":            prop("boolean", "预览估价而不真正创建，默认 true"),
				"wait":               prop("boolean", "提交后是否等待实例就绪，默认 false"),
				"idempotency_key":    prop("string", "幂等请求键，用于断线重试防止重复下单"),
			}, []string{"name", "max_runtime"}),
			Annotations: ToolAnnotations{Title: "Create Compute Instance", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false},
			mutating:    true,
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				name := argString(args, "name")
				maxRuntime := argString(args, "max_runtime")
				if name == "" || maxRuntime == "" {
					return nil, domain.E("INVALID_INPUT", "name 和 max_runtime 为必填参数")
				}
				dryRun := argBool(args, "dry_run", true)
				rate := argString(args, "max_points_per_day")
				if !dryRun && rate == "" {
					return nil, domain.E("COST_AUTH_REQUIRED", "dry_run=false 提交创建时必须提供用户批准的 max_points_per_day；请先以 dry_run=true 估价确认")
				}
				p := buildResourceArgs(args)
				p["name"] = name
				p["max_runtime"] = maxRuntime
				p["allocate_only"] = argBool(args, "allocate_only", false)
				p["cleanup"] = argStringDefault(args, "cleanup", "release")
				p["wait"] = false
				p["dry_run"] = dryRun
				if rate != "" {
					p["max_points_per_day"] = rate
				}
				if !dryRun {
					key := argString(args, "idempotency_key")
					if key == "" {
						key = uuid.NewString()
					}
					p["idempotency_key"] = key
				}
				var result map[string]any
				if err := s.callRPC(ctx, "instance.create", p, &result); err != nil {
					return nil, err
				}
				if !dryRun && argBool(args, "wait", false) {
					if id, _ := result["id"].(string); id != "" {
						var waited map[string]any
						if err := s.callRPC(ctx, "instance.wait", map[string]any{"operation": id}, &waited); err != nil {
							return nil, err
						}
						waited["operation_id"] = id
						return waited, nil
					}
				}
				if id, _ := result["id"].(string); id != "" {
					result["operation_id"] = id
				}
				return result, nil
			},
		},
		{
			Name:        "bupt_run_job",
			Description: "在已有实例或新分配实例上以后台托管方式提交作业（默认 dry_run=true）。新建实例提交时需先估价确认并传 dry_run=false 与 max_points_per_day。",
			InputSchema: objectSchema(map[string]any{
				"command":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "要执行的命令数组，如 [\"python\", \"train.py\"]"},
				"instance":           prop("string", "复用的已有托管实例名或 ID（留空则自动新建实例）"),
				"name":               prop("string", "作业名称"),
				"spec":               prop("string", "新建实例时的模板 ID 或 NAME[@VERSION]"),
				"preset":             prop("string", "新建实例时的预设名"),
				"gpu":                prop("string", "新建实例时的 GPU 配置"),
				"max_runtime":        prop("string", "有限运行时限，如 2h（新建实例必填）"),
				"cleanup":            propEnum("结束/到期清理策略", []string{"release", "stop", "none"}),
				"max_points_per_day": prop("string", "新建实例且 dry_run=false 时必填的授权日价上限"),
				"workdir":            prop("string", "远端工作目录"),
				"dry_run":            prop("boolean", "是否仅预览而不提交，默认 true"),
				"idempotency_key":    prop("string", "幂等请求键"),
			}, []string{"command"}),
			Annotations: ToolAnnotations{Title: "Run Managed Job", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false},
			mutating:    true,
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				cmd := argStringSlice(args, "command")
				if len(cmd) == 0 {
					return nil, domain.E("INVALID_INPUT", "command 必须是非空字符串数组")
				}
				dryRun := argBool(args, "dry_run", true)
				instance := argString(args, "instance")
				rate := argString(args, "max_points_per_day")
				if !dryRun && instance == "" && rate == "" {
					return nil, domain.E("COST_AUTH_REQUIRED", "新建实例运行作业在 dry_run=false 时必须提供 max_points_per_day；请先以 dry_run=true 预览估价")
				}
				p := buildResourceArgs(args)
				p["command"] = cmd
				p["detach"] = true
				p["wait"] = false
				p["dry_run"] = dryRun
				if instance != "" {
					p["target"] = instance
					if argString(args, "max_runtime") == "" && argString(args, "cleanup") == "" && argString(args, "preset") == "" {
						p["inherit_policy"] = true
					}
				}
				if name := argString(args, "name"); name != "" {
					p["name"] = name
				}
				if wd := argString(args, "workdir"); wd != "" {
					p["workdir"] = wd
				}
				if mr := argString(args, "max_runtime"); mr != "" {
					p["max_runtime"] = mr
				}
				if cl := argString(args, "cleanup"); cl != "" {
					p["cleanup"] = cl
				}
				if rate != "" {
					p["max_points_per_day"] = rate
				}
				if !dryRun {
					key := argString(args, "idempotency_key")
					if key == "" {
						key = uuid.NewString()
					}
					p["idempotency_key"] = key
				}
				var out any
				err := s.callRPC(ctx, "job.run", p, &out)
				return out, err
			},
		},
		{
			Name:        "bupt_job_status_and_logs",
			Description: "查看托管作业状态、退出码、清理状态以及最新尾部日志（自动截断保护上下文）。",
			InputSchema: objectSchema(map[string]any{
				"job_id":       prop("string", "作业 ID 或托管运行 ID（必填）"),
				"include_logs": prop("boolean", "是否附带日志输出，默认 true"),
				"stream":       propEnum("日志流：combined、stdout 或 stderr（默认 combined）", []string{"combined", "stdout", "stderr"}),
				"max_bytes":    propInt("最多返回的尾部日志字节数（默认 32768，最大 262144）", 256, hardLogMaxBytes),
			}, []string{"job_id"}),
			Annotations: ToolAnnotations{Title: "Inspect Job Status and Logs", ReadOnlyHint: true, IdempotentHint: true},
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				jobID := argString(args, "job_id")
				if jobID == "" {
					return nil, domain.E("INVALID_INPUT", "job_id 为必填参数")
				}
				var job any
				if err := s.callRPC(ctx, "job.get", map[string]any{"target": jobID}, &job); err != nil {
					return nil, err
				}
				resp := map[string]any{"job": job}
				if !argBool(args, "include_logs", true) {
					return resp, nil
				}
				stream := argStringDefault(args, "stream", "combined")
				if stream != "combined" && stream != "stdout" && stream != "stderr" {
					return nil, domain.E("INVALID_INPUT", "stream 必须是 combined、stdout 或 stderr")
				}
				maxBytes := argInt(args, "max_bytes", defaultLogMaxBytes)
				if maxBytes <= 0 {
					maxBytes = defaultLogMaxBytes
				}
				if maxBytes > hardLogMaxBytes {
					maxBytes = hardLogMaxBytes
				}
				b, err := s.backend()
				if err != nil {
					return nil, err
				}
				tail := newTailBuffer(maxBytes)
				_, streamErr := b.Stream(ctx, "job.logs", map[string]any{"target": jobID, "follow": false, "stream": stream}, nil, tail)
				if streamErr != nil {
					resp["logs_error"] = streamErr.Error()
				} else {
					resp["logs"] = tail.String()
					resp["logs_truncated"] = tail.Truncated()
				}
				return resp, nil
			},
		},
		{
			Name:        "bupt_stop_or_release_instance",
			Description: "停机（stop，保留算力预留与磁盘）或归还算力（release，需先停机）。不支持永久删除磁盘。",
			InputSchema: objectSchema(map[string]any{
				"instance":        prop("string", "实例名称或 ID（必填）"),
				"action":          propEnum("执行动作：stop 或 release（必填）", []string{"stop", "release"}),
				"force":           prop("boolean", "仅 action=stop 时有效：是否强制停机"),
				"wait":            prop("boolean", "是否等待平台确认完成，默认 false"),
				"dry_run":         prop("boolean", "是否仅预览而不提交，默认 false"),
				"idempotency_key": prop("string", "幂等请求键"),
			}, []string{"instance", "action"}),
			Annotations: ToolAnnotations{Title: "Stop or Release Instance", ReadOnlyHint: false, DestructiveHint: true, IdempotentHint: false},
			mutating:    true,
			handler: func(ctx context.Context, args map[string]any) (any, error) {
				target := argString(args, "instance")
				action := argString(args, "action")
				if target == "" {
					return nil, domain.E("INVALID_INPUT", "instance 为必填参数")
				}
				var method string
				switch action {
				case "stop":
					method = "instance.stop"
				case "release":
					method = "instance.release"
				default:
					return nil, domain.E("INVALID_INPUT", "action 必须是 stop 或 release")
				}
				dryRun := argBool(args, "dry_run", false)
				p := map[string]any{"target": target, "wait": false, "dry_run": dryRun}
				if action == "stop" && argBool(args, "force", false) {
					p["force"] = true
				}
				if !dryRun {
					key := argString(args, "idempotency_key")
					if key == "" {
						key = uuid.NewString()
					}
					p["idempotency_key"] = key
				}
				var result map[string]any
				if err := s.callRPC(ctx, method, p, &result); err != nil {
					return nil, err
				}
				if !dryRun && argBool(args, "wait", false) {
					if id, _ := result["id"].(string); id != "" {
						var waited map[string]any
						if err := s.callRPC(ctx, "instance.wait", map[string]any{"operation": id}, &waited); err != nil {
							return nil, err
						}
						waited["operation_id"] = id
						return waited, nil
					}
				}
				if id, _ := result["id"].(string); id != "" {
					result["operation_id"] = id
				}
				return result, nil
			},
		},
	}
}

func buildResourceArgs(args map[string]any) map[string]any {
	p := map[string]any{}
	if spec := argString(args, "spec"); spec != "" {
		p["spec_id"] = spec
	}
	if preset := argString(args, "preset"); preset != "" {
		p["preset"] = preset
	}
	res := map[string]any{}
	for _, k := range []string{"cpu", "memory", "gpu", "disk"} {
		if v := argString(args, k); v != "" {
			res[k] = v
		}
	}
	if len(res) > 0 {
		p["resources"] = res
	}
	return p
}

func objectSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func prop(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

func propEnum(desc string, values []string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func propInt(desc string, min, max int) map[string]any {
	return map[string]any{"type": "integer", "minimum": min, "maximum": max, "description": desc}
}

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func argStringDefault(args map[string]any, key, def string) string {
	if s := argString(args, key); s != "" {
		return s
	}
	return def
}

func argBool(args map[string]any, key string, def bool) bool {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func argInt(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n)
		}
	case float64:
		return int(x)
	case int:
		return x
	}
	return def
}

func argStringSlice(args map[string]any, key string) []string {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// tailBuffer retains only the last cap bytes written, preventing multi-megabyte
// training logs from overflowing an LLM client's context window.
type tailBuffer struct {
	cap       int
	buf       bytes.Buffer
	truncated bool
}

func newTailBuffer(limit int) *tailBuffer {
	return &tailBuffer{cap: limit}
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if t.cap <= 0 {
		return n, nil
	}
	if len(p) >= t.cap {
		t.buf.Reset()
		t.buf.Write(p[len(p)-t.cap:])
		t.truncated = true
		return n, nil
	}
	t.buf.Write(p)
	if t.buf.Len() > t.cap {
		excess := t.buf.Len() - t.cap
		t.buf.Next(excess)
		t.truncated = true
	}
	return n, nil
}

func (t *tailBuffer) String() string  { return t.buf.String() }
func (t *tailBuffer) Truncated() bool { return t.truncated }
