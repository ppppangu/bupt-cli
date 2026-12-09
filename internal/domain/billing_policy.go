package domain

import (
	"math"
	"strconv"
	"strings"
)

// Verified school billing policy notices aligned with the BUPT GPUHub billing
// manual (《计费统计》). Keep all CLI, TUI, and controller prompts pointing here
// so wording cannot drift from published rules.
const (
	BillingNoticeCreate       = "分配到计算资源（GPU/CPU/内存）后即开始计费；仅停机（stop）仍继续计费，归还算力（release）后计算资源停止计费。实例磁盘按校方《计费统计》出存储详单且不扣点，实际结算以学校账单为准。"
	BillingNoticeRestore      = "重新分配算力后 GPU/CPU/内存即开始计费；仅停机仍继续计费，归还算力后停止计算计费。原磁盘保留，按校方《计费统计》存储详单不扣点，实际结算以学校账单为准。"
	BillingNoticeStop         = "运行任务会中断，实例磁盘与计算预留均保留。仅停机期间 GPU/CPU/内存继续计费，如需停止计费请归还算力。"
	BillingNoticeRelease      = "正在运行的任务会中断。归还算力后 GPU/CPU/内存停止计费，实例磁盘保留在回收站；按校方《计费统计》存储详单不扣点。"
	BillingNoticeAllocateOnly = "仅申请或分配（分配到计算资源即开始计费，暂不启动）"
)

// CleanupSummary describes the billing and resource effect of a cleanup policy.
func CleanupSummary(mode string) string {
	switch mode {
	case string(CleanupRelease), "":
		return "停止并归还算力（计算资源停止计费，保留磁盘）"
	case string(CleanupStop):
		return "仅停机（保留计算预留并继续计费）"
	case string(CleanupNone):
		return "保留运行与算力（方便下载权重，需手动释放）"
	case string(CleanupDelete):
		return "永久删除实例及磁盘"
	default:
		return mode
	}
}

// FormatPoints formats a pointer to a point amount without scientific notation.
func FormatPoints(v *float64) string {
	if v == nil {
		return "—"
	}
	return FormatPointsValue(*v)
}

// FormatPointsValue formats a point amount into human-readable decimal text,
// avoiding scientific notation such as 1.4e-05.
func FormatPointsValue(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	if v == 0 {
		return "0"
	}
	if v > 0 && v < 0.0001 {
		return "< 0.0001"
	}
	if v < 0 && v > -0.0001 {
		return "> -0.0001"
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if _, frac, ok := strings.Cut(s, "."); ok && len(frac) > 6 {
		s = strings.TrimRight(strconv.FormatFloat(v, 'f', 4, 64), "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}
