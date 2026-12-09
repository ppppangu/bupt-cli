package cli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"

	"bupt.local/cli/internal/mcp"
	"github.com/spf13/cobra"
)

func (a *app) mcpCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "启动轻量 stdio MCP Server，供 Cursor / Cherry Studio / Claude Desktop 对话管理算力",
		Long:  "通过标准输入/输出运行 MCP (JSON-RPC 2.0) 服务，复用本地/远端控制器连接、鉴权与 agent_guard 硬预算护栏。",
		Args:  exactArgs(0),
	}
	readOnly := cmd.Flags().Bool("read-only", false, "仅暴露只读查询工具（隐藏创建、作业与停机/释放工具）")
	listTools := cmd.Flags().Bool("list-tools", false, "列出当前模式暴露的 MCP 工具并退出，不启动 stdio 服务")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		server := mcp.NewServer(mcp.Options{
			Version:     a.root.Version,
			ReadOnly:    *readOnly,
			CallTimeout: a.timeout,
			Backend: func() (mcp.Backend, error) {
				return a.getBackend()
			},
		})
		if *listTools {
			tools := server.Tools()
			if a.json || a.jsonl {
				return a.emit(map[string]any{"read_only": *readOnly, "tools": tools})
			}
			out := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(out, "工具名\t只读\t说明")
			for _, t := range tools {
				fmt.Fprintf(out, "%s\t%t\t%s\n", t.Name, t.Annotations.ReadOnlyHint, t.Description)
			}
			return out.Flush()
		}
		if err := a.rawOutput(); err != nil {
			return err
		}
		if a.dryRun {
			return usage("bupt mcp stdio 服务不支持 --dry-run；请使用 --list-tools 查看暴露工具，或在单次工具调用中传 dry_run=true")
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return server.Serve(ctx, a.options.In, a.options.Out)
	}
	return cmd
}
