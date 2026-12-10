package cli

import (
	"fmt"
	"strconv"
	"text/tabwriter"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/spf13/cobra"
)

func (a *app) poolsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pools",
		Aliases: []string{"pool"},
		Short:   "查看学校算力池实时空闲与排队情况",
		Args:    exactArgs(0),
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		var report domain.ComputePoolsReport
		if err := a.rpc(cmd.Context(), "pools.list", map[string]any{}, &report); err != nil {
			return err
		}
		if a.json || a.jsonl {
			return a.emit(report)
		}
		if a.ids {
			ids := make([]domain.ID, 0, len(report.Pools))
			for _, p := range report.Pools {
				ids = append(ids, p.ID)
			}
			return writeIDLines(a.options.Out, ids)
		}
		if len(report.Pools) == 0 {
			fmt.Fprintln(a.options.Out, "当前账号暂无可见算力池")
			return nil
		}
		out := tabwriter.NewWriter(a.options.Out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(out, "算力池\t节点(可调度/维护)\tGPU(已用/可调度)\tCPU(已用/可调度)\t内存(已用/可调度)\t运行中\t排队\t最快释放")
		now := time.Now()
		for _, p := range report.Pools {
			s := p.Summary
			gpu := "—"
			if s.TotalGPU > 0 {
				usedGPU := max(0, s.SchedulableGPU-s.IdleGPU)
				gpu = fmt.Sprintf("%s/%s 卡 (剩 %s)", formatPoolGPU(usedGPU), formatPoolGPU(s.SchedulableGPU), formatPoolGPU(s.IdleGPU))
			}
			usedCPU := max(0, s.SchedulableCPU-s.IdleCPU)
			cpu := fmt.Sprintf("%d/%d 核 (剩 %d)", usedCPU, s.SchedulableCPU, s.IdleCPU)
			usedMem := max(int64(0), s.SchedulableMemMiB-s.IdleMemMiB)
			mem := fmt.Sprintf("%.0f/%.0f GiB", float64(usedMem)/1024.0, float64(s.SchedulableMemMiB)/1024.0)
			hosts := fmt.Sprintf("%d/%d", max(0, s.OnlineHosts-s.DrainedHosts), s.DrainedHosts)
			eta := "—"
			if s.NextReleaseAt > 0 {
				eta = formatPoolETA(time.Unix(s.NextReleaseAt, 0), now)
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\t%d\t%d\t%s\n",
				scalar(p.DisplayName), hosts, gpu, cpu, mem, s.AllocatedCount, s.QueuingCount, eta)
		}
		return out.Flush()
	}
	return cmd
}

func formatPoolGPU(hundredths int) string {
	return strconv.FormatFloat(float64(hundredths)/100.0, 'f', -1, 64)
}

func formatPoolETA(at, now time.Time) string {
	d := at.Sub(now)
	if d <= 0 {
		return "即将释放"
	}
	if d > 24*time.Hour {
		return "> 24 小时"
	}
	mins := int(d.Minutes())
	if mins < 1 {
		return "< 1 分钟"
	}
	if mins < 60 {
		return fmt.Sprintf("%d 分钟后", mins)
	}
	h, m := mins/60, mins%60
	if m == 0 {
		return fmt.Sprintf("%d 小时后", h)
	}
	return fmt.Sprintf("%d 小时 %d 分后", h, m)
}
