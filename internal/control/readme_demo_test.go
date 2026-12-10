package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"bupt.local/cli/internal/client"
	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/platform"
)

const demoModel = "qwen-demo"

type readmeSchool struct {
	*tuiSchool
}

func (s *readmeSchool) Specs(ctx context.Context) ([]domain.Spec, error) {
	spec, err := s.Spec(ctx, "9")
	return []domain.Spec{spec}, err
}

func (s *readmeSchool) Spec(context.Context, domain.ID) (domain.Spec, error) {
	return domain.Spec{ID: "9", Name: "gpu-a", Version: "PyTorch", Options: map[string]any{
		"poolName": "instance", "poolDisplayName": "普惠1号资源池", "autoApprove": true,
		"resourceSummary":     map[string]any{"gpu": 100, "cpu": 4, "memory": 16384},
		"resourceConstraints": `{"900":{"role":"workStation","constraints":[{"type":"GPU","value":"1:A100-40GB:40960","options":"0.5:A100-40GB:20480,1:A100-40GB:40960"},{"type":"CPU","value":"4","options":"2,4"},{"type":"Memory","value":"16384","options":"8192,16384"}]}}`,
	}}, nil
}

func (s *readmeSchool) ComputePools(context.Context) ([]domain.ComputePool, error) {
	now := time.Now()
	return []domain.ComputePool{
		{
			ID: "1216630361178131", Name: "instance", DisplayName: "普惠1号资源池",
			HostNodes: []domain.ComputePoolHost{
				{ID: "1", Hostname: "n1", State: "online", CPU: 128, CPUIdle: 0, MemoryMiB: 515752, MemoryIdleMiB: 24232, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 0},
				{ID: "2", Hostname: "n2", State: "online", CPU: 128, CPUIdle: 32, MemoryMiB: 515752, MemoryIdleMiB: 147112, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 200},
				{ID: "3", Hostname: "n3", State: "online", CPU: 128, CPUIdle: 0, MemoryMiB: 515752, MemoryIdleMiB: 24232, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 0},
				{ID: "4", Hostname: "n4", State: "online", Drained: true, CPU: 128, CPUIdle: 16, MemoryMiB: 515752, MemoryIdleMiB: 85672, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 100},
			},
			AllocatedNodes: []domain.ComputePoolAlloc{
				{ID: "a1", AppID: "501", AppName: "llm-sft", NodeName: "n1", Hostname: "n1", CPU: 16, GPU: 100, MemoryMiB: 61440, ExpStopAt: now.Add(15 * time.Minute).Unix()},
				{ID: "a2", AppID: "502", AppName: "cv-eval", NodeName: "n1", Hostname: "n2", CPU: 8, GPU: 50, MemoryMiB: 30720, ExpStopAt: now.Add(52 * time.Minute).Unix()},
				{ID: "a3", AppID: "503", AppName: "rag-exp", NodeName: "n1", Hostname: "n3", CPU: 16, GPU: 100, MemoryMiB: 61440, ExpStopAt: now.Add(2 * time.Hour).Unix()},
			},
			QueuingApps: []domain.ComputePoolQueue{
				{ID: "901", Name: "train-vit", CPU: 32, GPU: 200, MemoryMiB: 122880},
				{ID: "19", Name: "course-dev", CPU: 8, GPU: 50, MemoryMiB: 30720},
			},
			Summary: domain.ComputePoolSummary{
				TotalHosts: 4, OnlineHosts: 4, DrainedHosts: 1,
				TotalGPU: 3200, SchedulableGPU: 2400, IdleGPU: 200,
				TotalCPU: 512, SchedulableCPU: 384, IdleCPU: 32,
				SchedulableMemMiB: 1516536, IdleMemMiB: 164856,
				AllocatedCount: 18, QueuingCount: 2,
				NextReleaseAt: now.Add(15 * time.Minute).Unix(),
			},
		},
		{
			ID: "1273220095295488", Name: "arm-instance", DisplayName: "ARM资源池",
			HostNodes: []domain.ComputePoolHost{
				{ID: "21", Hostname: "m21", State: "online", CPU: 64, CPUIdle: 64, MemoryMiB: 451195, MemoryIdleMiB: 451195, ReservedMemMiB: 10240},
				{ID: "22", Hostname: "m22", State: "online", CPU: 64, CPUIdle: 64, MemoryMiB: 451195, MemoryIdleMiB: 451195, ReservedMemMiB: 10240},
			},
			Summary: domain.ComputePoolSummary{
				TotalHosts: 2, OnlineHosts: 2,
				TotalCPU: 128, SchedulableCPU: 128, IdleCPU: 128,
				SchedulableMemMiB: 881910, IdleMemMiB: 881910,
			},
		},
	}, nil
}

func (s *readmeSchool) ComputePage(ctx context.Context, section string, page, limit int, group string) (platform.ComputePage, error) {
	if section == "billing.history" {
		return platform.ComputePage{
			Section: section, Page: page, Limit: limit, Total: 1,
			Items: []map[string]any{
				{"id": 1, "balance": json.Number("999.22"), "createdAt": time.Now().Format("2006-01-02 15:04:05")},
			},
		}, nil
	}
	return s.tuiSchool.ComputePage(ctx, section, page, limit, group)
}

func (s *readmeSchool) Submit(ctx context.Context, req domain.TaskRequest) (domain.TaskResult, error) {
	var delay time.Duration
	switch req.Type {
	case "CreateAppTask":
		delay = 1400 * time.Millisecond
	case "StartAppTask":
		delay = 2400 * time.Millisecond
	}
	if delay > 0 {
		select {
		case <-ctx.Done():
			return domain.TaskResult{}, ctx.Err()
		case <-time.After(delay):
		}
	}
	result, err := s.lifecyclePlatform.Submit(ctx, req)
	if err == nil && req.Type == "CreateAppTask" {
		s.mu.Lock()
		for index := range s.snap.Instances {
			instance := &s.snap.Instances[index]
			if instance.ID == result.InstanceID {
				for node := range instance.Nodes {
					instance.Nodes[node].Resources = map[string]any{
						"gpu": 100, "gpuType": "A100-40GB", "gpuMem": 40960, "cpu": 4, "memory": 16384,
					}
				}
				break
			}
		}
		s.mu.Unlock()
	}
	return result, err
}

func (s *readmeSchool) PortalPage(ctx context.Context, a domain.PortalAccount, p domain.PortalInput) (domain.PortalPage, error) {
	page, err := s.tuiSchool.PortalPage(ctx, a, p)
	if p.Section == "model" {
		in1, out1 := 0.25, 0.50
		in2, out2 := 0.10, 0.20
		in3 := 0.05
		lat1, lat2, lat3 := 320.0, 180.0, 95.0
		page.Models = []domain.PortalModel{
			{ID: demoModel, Name: "Qwen Demo", Kind: "chat", Health: "ok", Context: "64K", InputPrice: &in1, OutputPrice: &out1, LatencyMS: &lat1},
			{ID: "qwen-lite", Name: "Qwen Lite", Kind: "chat", Health: "ok", Context: "32K", InputPrice: &in2, OutputPrice: &out2, LatencyMS: &lat2},
			{ID: "bge-demo", Name: "BGE Demo", Kind: "embedding", Health: "ok", Context: "8K", InputPrice: &in3, LatencyMS: &lat3},
		}
	}
	if p.Section == "guide" {
		page.Data["base_url"] = "https://myai.bupt.edu.cn/llm-gw/v1"
	}
	if p.Section == "usage" {
		window := client.SchoolUsageWindow(time.Now(), p.Days)
		dates := make([]string, 0, p.Days)
		inSeries := make([]int, 0, p.Days)
		outSeries := make([]int, 0, p.Days)
		for day := p.Days; day > 0; day-- {
			dates = append(dates, client.SchoolUsageWindow(time.Now(), day).Start)
			inSeries = append(inSeries, 1200+day*180)
			outSeries = append(outSeries, 680+day*110)
		}
		page.Data = map[string]any{
			"days":             window.Days,
			"dates":            dates,
			"inputSeries":      inSeries,
			"outputSeries":     outSeries,
			"periodCalls":      42 + len(s.input),
			"periodTokens":     18420 + len(s.input)*34,
			"periodCostPoints": 1.85 + s.cost,
			"successRate":      100.0,
			"usageAvailable":   true,
			"models": []map[string]any{
				{"model": demoModel, "calls": 30 + len(s.input), "totalTokens": 14200, "costPoints": 1.45 + s.cost},
				{"model": "bge-demo", "calls": 12, "totalTokens": 4220, "costPoints": 0.40},
			},
		}
	}
	return page, err
}

func (s *readmeSchool) RunModelTrial(_ context.Context, base string, r domain.TrialRequest, key string) (domain.TrialResult, error) {
	messages, ok := r.Body["messages"].([]map[string]string)
	if !ok || len(messages) == 0 || key != "fixture-private-primary" || r.Path != "/chat/completions" ||
		r.Model != demoModel || base != "https://myai.bupt.edu.cn/llm-gw/v1" || messages[len(messages)-1]["role"] != "user" {
		return domain.TrialResult{}, domain.E("FIXTURE_MISMATCH", "模型、密钥或请求格式错误")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.input = append(s.input, messages[len(messages)-1]["content"])
	cost, input, output, total := 0.000014, 12, 22, 34
	s.cost += cost
	return domain.TrialResult{
		Model: demoModel, Kind: "chat", RequestID: "demo-request", ElapsedMS: 328,
		Answer:     "GPU 擅长并行处理大量同类计算，适合模型训练与推理；CPU 擅长复杂控制流和通用任务。",
		CostPoints: &cost, Usage: &domain.TrialUsage{Prompt: &input, Completion: &output, Total: &total},
	}, nil
}

func (s *readmeSchool) StreamModelTrial(ctx context.Context, base string, r domain.TrialRequest, key string, onDelta func(domain.TrialDelta) error) (domain.TrialResult, error) {
	res, err := s.RunModelTrial(ctx, base, r, key)
	if err != nil {
		return domain.TrialResult{}, err
	}
	runes := []rune(res.Answer)
	chunk := max(4, len(runes)/5)
	for i := 0; i < len(runes); i += chunk {
		end := min(len(runes), i+chunk)
		finish := ""
		if end == len(runes) {
			finish = "stop"
		}
		if err := onDelta(domain.TrialDelta{Text: string(runes[i:end]), Finish: finish}); err != nil {
			return domain.TrialResult{}, err
		}
		time.Sleep(60 * time.Millisecond)
	}
	return res, nil
}

func TestREADMEWorkflow(t *testing.T) {
	name := os.Getenv("BUPT_DEMO_WORKFLOW")
	switch name {
	case "":
		t.Skip("run docs/demo/record.sh to record a README workflow")
	case "tui-compute", "tui-model", "tui-integration", "cli-demo", "gitbook-shots":
	default:
		t.Fatalf("unknown demo workflow %q", name)
	}
	vhs, err := exec.LookPath("vhs")
	if err != nil {
		t.Fatal(err)
	}
	c, school, _ := lifecycleController(t)
	school.snap.Instances = []domain.Instance{
		{ID: "19", OwnerID: "7", UserID: "7", Name: "course-dev", State: "stopped", SpecID: "9", ReserveType: "manual"},
	}
	ui := &tuiSchool{lifecyclePlatform: school, keys: []domain.PortalKey{
		{ID: "primary", Name: "课程调试", Masked: "demo-…01", Status: "active", Models: []string{demoModel, "qwen-lite"}},
		{ID: "backup", Name: "程序开发", Masked: "demo-…02", Status: "active", Models: []string{demoModel, "bge-demo"}},
	}}
	adapter := &readmeSchool{tuiSchool: ui}
	_, bin, cfg, socket, dir, ssh := serveTerminalFixture(t, c, ui, adapter, "gpu-lab")
	compBal := 999.22
	c.accountTicket("test").computeBalance("", &compBal, "2026-12-10 10:00")
	_ = c.Vault.Put(c.portalNamespace("test")+"compute-balance", observedComputeBalance{Balance: &compBal, At: "2026-12-10 10:00", SavedAt: time.Now().UTC()})
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, name+".gif")
	screen := filepath.Join(dir, name+".ascii")
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, vhs, "-o", out, "-o", screen, filepath.Join(repo, "docs/demo/tapes", name+".tape"))
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "BUPT_") || strings.HasPrefix(e, "XDG_") || strings.HasPrefix(e, "PATH=") || strings.HasPrefix(e, "HISTFILE=")
	}), "PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"BUPT_CONFIG="+cfg, "BUPT_CONTROLLER_SOCKET="+socket, "BUPT_DEMO_FIXTURE=1", "BUPT_NO_PROJECT=1",
		"XDG_DATA_HOME="+dir, "XDG_STATE_HOME="+dir, "XDG_CONFIG_HOME="+dir, "HISTFILE=/dev/null", "TZ=Asia/Shanghai")
	output, err := cmd.CombinedOutput()
	if err != nil || strings.Contains(string(output), "could not match") || strings.Contains(string(output), "timed out") {
		t.Fatalf("VHS %s: %v\n%s", name, err, output)
	}
	t.Log(string(output))
	if name == "gitbook-shots" {
		shots := []string{
			"workbench.png", "key-scope.png", "model-catalog.png", "model-reply.png",
			"compute-pools.png", "gpu-quote.png", "billing-overview.png",
		}
		destDir := filepath.Join(repo, "docs/guide/.gitbook/assets")
		for _, shot := range shots {
			src := filepath.Join(dir, shot)
			data, err := os.ReadFile(src)
			if err != nil || len(data) < 1024 || string(data[:4]) != "\x89PNG" {
				t.Fatalf("invalid screenshot %s: err=%v len=%d", shot, err, len(data))
			}
			writeAtomicAsset(t, filepath.Join(destDir, shot), data)
		}
		return
	}
	checkREADMEWorkflow(t, name, dir, school, ui, ssh)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 4*1024*1024 || !strings.HasPrefix(string(data[:min(6, len(data))]), "GIF8") {
		t.Fatalf("invalid demo GIF or size exceeds 4 MiB: %d bytes", len(data))
	}
	writeAtomicAsset(t, filepath.Join(repo, "docs/demo/assets", name+".gif"), data)
	if name == "tui-compute" || name == "tui-model" || name == "tui-integration" {
		writeAtomicAsset(t, filepath.Join(repo, "docs/guide/.gitbook/assets", name+".gif"), data)
	}
}

func writeAtomicAsset(t *testing.T, path string, data []byte) {
	t.Helper()
	file, err := os.CreateTemp(filepath.Dir(path), ".record-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Chmod(0644); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		t.Fatal(err)
	}
}

func checkREADMEWorkflow(t *testing.T, name, dir string, school *lifecyclePlatform, ui *tuiSchool, ssh *streamTestSSH) {
	t.Helper()
	if name == "tui-compute" || name == "cli-demo" {
		for _, op := range []string{"CreateAppTask", "AppReserveTask", "StartAppTask", "StopAppTask"} {
			if school.count(op) != 1 {
				t.Fatalf("expected one %s, got %d", op, school.count(op))
			}
		}
		if school.count("ForceStopAppTask") != 0 || school.count("RemoveAppTask") != 0 {
			t.Fatal("stop caused an unexpected side effect")
		}
		snap, err := school.Sync(t.Context())
		if err != nil || !slices.ContainsFunc(snap.Instances, func(i domain.Instance) bool {
			return i.Name == "lab" && i.State == "stopped" && i.Reserved &&
				len(i.Nodes) == 1 && number(i.Nodes[0].Resources["gpu"]) == 100
		}) {
			t.Fatalf("lab did not stop with its allocation intact: %+v %v", snap.Instances, err)
		}
		ssh.mu.Lock()
		defer ssh.mu.Unlock()
		if !slices.Equal(ssh.shellInput, []string{"hostname", "exit"}) {
			t.Fatalf("interactive SSH input %q", ssh.shellInput)
		}
	}
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if name == "tui-model" {
		if !slices.Equal(ui.input, []string{"GPU 和 CPU 有什么区别？"}) || ui.cost != 0.000014 {
			t.Fatalf("inference input %q or cost %v", ui.input, ui.cost)
		}
	} else if len(ui.input) != 0 || ui.cost != 0 {
		t.Fatal("an example or compute demo triggered a model call")
	}
	if name == "tui-integration" {
		for _, example := range []struct{ file, prefix string }{{"example.py", "import "}, {"example.sh", "curl "}} {
			data, err := os.ReadFile(filepath.Join(dir, example.file))
			code := string(data)
			if err != nil || !strings.Contains(code, example.prefix) || !strings.Contains(code, demoModel) ||
				!strings.Contains(code, "https://myai.bupt.edu.cn/llm-gw/v1") || !strings.Contains(code, "BUPT_API_KEY") ||
				strings.Contains(code, "fixture-private") {
				t.Fatalf("invalid or unsafe %s: %v", example.file, err)
			}
		}
	}
}
