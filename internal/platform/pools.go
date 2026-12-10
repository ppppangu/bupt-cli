package platform

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
)

// ComputePools fetches live school compute pool utilization, host nodes,
// allocated instances, and queuing apps from GET /api/meter/pools.
func (c *Client) ComputePools(ctx context.Context) ([]domain.ComputePool, error) {
	var raw any
	if err := c.jsonRequest(ctx, "GET", "/api/meter/pools", nil, &raw); err != nil {
		return nil, err
	}
	if m := object(raw); m != nil {
		for _, key := range []string{"errCode", "retCode", "code"} {
			if v, ok := m[key]; ok && integer(v) != 0 {
				return nil, domain.E(fmt.Sprintf("COMPUTE_%d", integer(v)), "学校暂未返回算力池数据。")
			}
		}
		if v, ok := m["data"]; ok {
			raw = v
		}
	}
	items := array(raw)
	if items == nil {
		return nil, domain.E("COMPUTE_PROTOCOL", "学校返回的算力池格式与预期不符。")
	}
	now := time.Now().Unix()
	out := make([]domain.ComputePool, 0, len(items))
	for _, entry := range items {
		m := object(entry)
		if m == nil {
			continue
		}
		pool := parseComputePool(m, now)
		if pool.Name == "" && pool.DisplayName == "" && pool.ID == "" {
			continue
		}
		out = append(out, pool)
	}
	return out, nil
}

func parseComputePool(m map[string]any, nowUnix int64) domain.ComputePool {
	name := stringValue(m["name"])
	display := stringValue(m["displayName"])
	if display == "" {
		display = name
	}
	p := domain.ComputePool{
		ID:             id(m["eid"]),
		Name:           name,
		DisplayName:    display,
		HostNodes:      []domain.ComputePoolHost{},
		AllocatedNodes: []domain.ComputePoolAlloc{},
		QueuingApps:    []domain.ComputePoolQueue{},
	}
	for _, rawHost := range array(m["hostNodes"]) {
		hm := object(rawHost)
		if hm == nil {
			continue
		}
		h := domain.ComputePoolHost{
			ID:                  id(hm["eid"]),
			Hostname:            stringValue(hm["hostname"]),
			State:               stringValue(hm["state"]),
			Drained:             boolValue(hm["drained"]),
			CPU:                 int(integer(hm["cpu"])),
			CPUIdle:             int(integer(hm["cpuIdle"])),
			MemoryMiB:           integer(hm["memory"]),
			MemoryIdleMiB:       integer(hm["memoryIdle"]),
			ReservedMemMiB:      integer(hm["reservedMemInMB"]),
			GPUForContainer:     int(integer(hm["gpuForContainer"])),
			GPUForContainerIdle: int(integer(hm["gpuForContainerIdle"])),
			GPUForQemu:          int(integer(hm["gpuForQemu"])),
			GPUForQemuIdle:      int(integer(hm["gpuForQemuIdle"])),
		}
		p.HostNodes = append(p.HostNodes, h)
	}
	slices.SortFunc(p.HostNodes, func(a, b domain.ComputePoolHost) int {
		return compareNaturalHost(a.Hostname, b.Hostname)
	})

	for _, rawNode := range array(m["nodes"]) {
		nm := object(rawNode)
		if nm == nil {
			continue
		}
		p.AllocatedNodes = append(p.AllocatedNodes, domain.ComputePoolAlloc{
			ID:        id(nm["eid"]),
			AppID:     id(nm["appEid"]),
			AppName:   stringValue(nm["appName"]),
			NodeName:  stringValue(nm["name"]),
			Hostname:  stringValue(nm["hostname"]),
			Type:      stringValue(nm["type"]),
			Role:      stringValue(nm["roleType"]),
			CPU:       int(integer(nm["cpuUsage"])),
			GPU:       int(integer(nm["gpuUsage"])),
			MemoryMiB: integer(nm["memoryUsage"]),
			ExpStopAt: integer(nm["expStopAt"]),
		})
	}
	slices.SortStableFunc(p.AllocatedNodes, func(a, b domain.ComputePoolAlloc) int {
		if a.ExpStopAt == b.ExpStopAt {
			return cmp.Compare(a.AppName, b.AppName)
		}
		if a.ExpStopAt <= 0 {
			return 1
		}
		if b.ExpStopAt <= 0 {
			return -1
		}
		return cmp.Compare(a.ExpStopAt, b.ExpStopAt)
	})

	for _, rawQ := range array(m["queuingApps"]) {
		qm := object(rawQ)
		if qm == nil {
			continue
		}
		p.QueuingApps = append(p.QueuingApps, domain.ComputePoolQueue{
			ID:        id(qm["eid"]),
			Name:      stringValue(qm["name"]),
			CPU:       int(integer(qm["cpuUsage"])),
			GPU:       int(integer(qm["gpuUsage"])),
			MemoryMiB: integer(qm["memoryUsage"]),
			ExpStopAt: integer(qm["expStopAt"]),
		})
	}

	var s domain.ComputePoolSummary
	s.TotalHosts = len(p.HostNodes)
	s.AllocatedCount = len(p.AllocatedNodes)
	s.QueuingCount = len(p.QueuingApps)
	for _, h := range p.HostNodes {
		s.TotalGPU += h.TotalGPU()
		s.TotalCPU += h.CPU
		if h.State == "online" {
			s.OnlineHosts++
		}
		if h.Drained {
			s.DrainedHosts++
		}
		if h.Schedulable() {
			s.SchedulableGPU += h.TotalGPU()
			s.IdleGPU += h.IdleGPU()
			s.SchedulableCPU += h.CPU
			s.IdleCPU += h.CPUIdle
			s.SchedulableMemMiB += h.UsableMemMiB()
			s.IdleMemMiB += h.IdleMemMiB()
		}
	}
	hasGPUPool := s.TotalGPU > 0
	for _, n := range p.AllocatedNodes {
		if n.ExpStopAt <= nowUnix {
			continue
		}
		if hasGPUPool && n.GPU <= 0 {
			continue
		}
		if s.NextReleaseAt == 0 || n.ExpStopAt < s.NextReleaseAt {
			s.NextReleaseAt = n.ExpStopAt
		}
	}
	p.Summary = s
	return p
}

func compareNaturalHost(a, b string) int {
	pa, na, oka := splitHostSuffix(a)
	pb, nb, okb := splitHostSuffix(b)
	if oka && okb && pa == pb {
		return cmp.Compare(na, nb)
	}
	return cmp.Compare(a, b)
}

func splitHostSuffix(s string) (string, int, bool) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == len(s) {
		return s, 0, false
	}
	n, err := strconv.Atoi(s[i:])
	if err != nil {
		return s, 0, false
	}
	return strings.ToLower(s[:i]), n, true
}
