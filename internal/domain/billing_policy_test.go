package domain

import (
	"math"
	"strings"
	"testing"
)

func TestFormatPointsAvoidsScientificNotation(t *testing.T) {
	cases := []struct {
		name string
		val  float64
		want string
	}{
		{"zero", 0, "0"},
		{"negative_zero", math.Copysign(0, -1), "0"},
		{"tiny_positive", 1.4e-05, "< 0.0001"},
		{"tiny_boundary", 0.0000999, "< 0.0001"},
		{"threshold", 0.0001, "0.0001"},
		{"small_exact", 0.00015, "0.00015"},
		{"typical", 0.42, "0.42"},
		{"one_point_two_five", 1.25, "1.25"},
		{"integer", 14, "14"},
		{"float_noise", 0.1 + 0.2, "0.3"},
		{"large", 1234567.5, "1234567.5"},
		{"nan", math.NaN(), "—"},
		{"inf", math.Inf(1), "—"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := tc.val
			got := FormatPoints(&v)
			if got != tc.want {
				t.Fatalf("FormatPoints(%v) = %q, want %q", tc.val, got, tc.want)
			}
			if strings.ContainsAny(got, "eE") {
				t.Fatalf("unexpected scientific notation in %q", got)
			}
		})
	}
	if got := FormatPoints(nil); got != "—" {
		t.Fatalf("FormatPoints(nil) = %q, want —", got)
	}
}

func TestTrialResultMetricsUsesReadablePoints(t *testing.T) {
	tiny := 1.4e-05
	r := TrialResult{CostPoints: &tiny, ElapsedMS: 500}
	m := r.Metrics()
	if !strings.Contains(m, "费用 < 0.0001 积分") {
		t.Fatalf("expected human-readable tiny cost, got %q", m)
	}
	if strings.Contains(m, "e-") {
		t.Fatalf("scientific notation leaked into metrics: %q", m)
	}
}
