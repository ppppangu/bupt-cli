package platform

import (
	"testing"
	"time"
)

func TestParseComputePoolSummaryAndHostSort(t *testing.T) {
	now := time.Now().Unix()
	raw := map[string]any{
		"eid":         1216630361178131,
		"name":        "instance",
		"displayName": "普惠1号资源池",
		"hostNodes": []any{
			map[string]any{
				"eid": 10, "hostname": "n10", "state": "online", "drained": false,
				"cpu": 128, "cpuIdle": 16, "memory": 515752, "memoryIdle": 85672, "reservedMemInMB": 10240,
				"gpuForContainer": 800, "gpuForContainerIdle": 100, "gpuForQemu": 0, "gpuForQemuIdle": 0,
			},
			map[string]any{
				"eid": 2, "hostname": "n2", "state": "online", "drained": true,
				"cpu": 128, "cpuIdle": 32, "memory": 515752, "memoryIdle": 120000, "reservedMemInMB": 10240,
				"gpuForContainer": 800, "gpuForContainerIdle": 200, "gpuForQemu": 0, "gpuForQemuIdle": 0,
			},
			map[string]any{
				"eid": 1, "hostname": "n1", "state": "online", "drained": false,
				"cpu": 128, "cpuIdle": 0, "memory": 515752, "memoryIdle": 24232, "reservedMemInMB": 10240,
				"gpuForContainer": 800, "gpuForContainerIdle": 0, "gpuForQemu": 0, "gpuForQemuIdle": 0,
			},
		},
		"nodes": []any{
			map[string]any{"eid": 101, "appEid": 501, "appName": "later", "name": "n1", "hostname": "n1", "cpuUsage": 16, "gpuUsage": 100, "memoryUsage": 61440, "expStopAt": now + 3600},
			map[string]any{"eid": 102, "appEid": 502, "appName": "sooner", "name": "n1", "hostname": "n1", "cpuUsage": 8, "gpuUsage": 50, "memoryUsage": 30720, "expStopAt": now + 600},
		},
		"queuingApps": []any{
			map[string]any{"eid": 901, "name": "q1", "cpuUsage": 8, "gpuUsage": 50, "memoryUsage": 30720},
		},
	}

	pool := parseComputePool(raw, now)
	if pool.DisplayName != "普惠1号资源池" || pool.Name != "instance" {
		t.Fatalf("unexpected pool header: %+v", pool)
	}
	if len(pool.HostNodes) != 3 || pool.HostNodes[0].Hostname != "n1" || pool.HostNodes[1].Hostname != "n2" || pool.HostNodes[2].Hostname != "n10" {
		t.Fatalf("host nodes not naturally sorted: %+v", pool.HostNodes)
	}
	// Drained node n2 is excluded from schedulable/idle GPU & CPU counts!
	s := pool.Summary
	if s.TotalHosts != 3 || s.OnlineHosts != 3 || s.DrainedHosts != 1 {
		t.Fatalf("host counts mismatch: %+v", s)
	}
	if s.TotalGPU != 2400 || s.SchedulableGPU != 1600 || s.IdleGPU != 100 {
		t.Fatalf("GPU summary mismatch (drained host should be excluded from schedulable/idle): %+v", s)
	}
	if s.SchedulableCPU != 256 || s.IdleCPU != 16 {
		t.Fatalf("CPU summary mismatch: %+v", s)
	}
	// Usable memory on n1+n10: (515752-10240)*2 = 1011024; Idle: (24232-10240)+(85672-10240) = 13992+75432 = 89424
	if s.SchedulableMemMiB != 1011024 || s.IdleMemMiB != 89424 {
		t.Fatalf("memory summary mismatch: %+v", s)
	}
	if s.NextReleaseAt != now+600 {
		t.Fatalf("expected earliest release at %d, got %d", now+600, s.NextReleaseAt)
	}
	if len(pool.AllocatedNodes) != 2 || pool.AllocatedNodes[0].AppName != "sooner" {
		t.Fatalf("allocated nodes not sorted by soonest expiry: %+v", pool.AllocatedNodes)
	}
	if s.QueuingCount != 1 || pool.QueuingApps[0].Name != "q1" {
		t.Fatalf("queuing apps mismatch: %+v", pool.QueuingApps)
	}
}
