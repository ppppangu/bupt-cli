package domain

import "time"

type ComputePool struct {
	ID             ID                 `json:"id"`
	Name           string             `json:"name"`
	DisplayName    string             `json:"display_name"`
	HostNodes      []ComputePoolHost  `json:"host_nodes"`
	AllocatedNodes []ComputePoolAlloc `json:"allocated_nodes"`
	QueuingApps    []ComputePoolQueue `json:"queuing_apps"`
	Summary        ComputePoolSummary `json:"summary"`
}

type ComputePoolHost struct {
	ID                  ID     `json:"id"`
	Hostname            string `json:"hostname"`
	State               string `json:"state"`
	Drained             bool   `json:"drained"`
	CPU                 int    `json:"cpu"`
	CPUIdle             int    `json:"cpu_idle"`
	MemoryMiB           int64  `json:"memory_mib"`
	MemoryIdleMiB       int64  `json:"memory_idle_mib"`
	ReservedMemMiB      int64  `json:"reserved_mem_mib"`
	GPUForContainer     int    `json:"gpu_for_container"`
	GPUForContainerIdle int    `json:"gpu_for_container_idle"`
	GPUForQemu          int    `json:"gpu_for_qemu"`
	GPUForQemuIdle      int    `json:"gpu_for_qemu_idle"`
}

func (h ComputePoolHost) TotalGPU() int { return h.GPUForContainer + h.GPUForQemu }
func (h ComputePoolHost) IdleGPU() int  { return h.GPUForContainerIdle + h.GPUForQemuIdle }
func (h ComputePoolHost) UsableMemMiB() int64 {
	return max(0, h.MemoryMiB-h.ReservedMemMiB)
}
func (h ComputePoolHost) IdleMemMiB() int64 {
	used := max(0, h.MemoryMiB-h.MemoryIdleMiB)
	return max(0, h.UsableMemMiB()-used)
}
func (h ComputePoolHost) Schedulable() bool {
	return h.State == "online" && !h.Drained
}

type ComputePoolAlloc struct {
	ID        ID     `json:"id"`
	AppID     ID     `json:"app_id"`
	AppName   string `json:"app_name"`
	NodeName  string `json:"node_name"`
	Hostname  string `json:"hostname"`
	Type      string `json:"type"`
	Role      string `json:"role"`
	CPU       int    `json:"cpu"`
	GPU       int    `json:"gpu"` // hundredths of a GPU (e.g. 50 = 0.5 GPU)
	MemoryMiB int64  `json:"memory_mib"`
	ExpStopAt int64  `json:"exp_stop_at"`
}

type ComputePoolQueue struct {
	ID        ID     `json:"id"`
	Name      string `json:"name"`
	CPU       int    `json:"cpu"`
	GPU       int    `json:"gpu"` // hundredths of a GPU
	MemoryMiB int64  `json:"memory_mib"`
	ExpStopAt int64  `json:"exp_stop_at"`
}

type ComputePoolSummary struct {
	TotalHosts        int   `json:"total_hosts"`
	OnlineHosts       int   `json:"online_hosts"`
	DrainedHosts      int   `json:"drained_hosts"`
	SchedulableGPU    int   `json:"schedulable_gpu"`
	IdleGPU           int   `json:"idle_gpu"`
	TotalGPU          int   `json:"total_gpu"`
	SchedulableCPU    int   `json:"schedulable_cpu"`
	IdleCPU           int   `json:"idle_cpu"`
	TotalCPU          int   `json:"total_cpu"`
	SchedulableMemMiB int64 `json:"schedulable_mem_mib"`
	IdleMemMiB        int64 `json:"idle_mem_mib"`
	AllocatedCount    int   `json:"allocated_count"`
	QueuingCount      int   `json:"queuing_count"`
	NextReleaseAt     int64 `json:"next_release_at,omitempty"`
}

type ComputePoolsReport struct {
	ObservedAt time.Time     `json:"observed_at"`
	Pools      []ComputePool `json:"pools"`
}
