package diagnose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mago/internal/config"
	"mago/internal/downloader"
)

func TestRegistryIsExtensibleAndCountsVerdict(t *testing.T) {
	r := &Registry{}
	r.Register(
		CheckFunc{Name: "always-ok", Fn: func(context.Context, Env) Result {
			return Result{Status: StatusOK, Title: "OK"}
		}},
		CheckFunc{Name: "always-warn", Fn: func(context.Context, Env) Result {
			return Result{Status: StatusWarn, Title: "WARN"}
		}},
		CheckFunc{Name: "always-fail", Fn: func(context.Context, Env) Result {
			return Result{Status: StatusFail, Title: "FAIL"}
		}},
	)
	report := r.Run(context.Background(), Env{})
	if len(report.Results) != 3 || report.OK != 1 || report.Warn != 1 || report.Fail != 1 {
		t.Fatalf("统计错误: %+v", report)
	}
	if report.Results[0].ID != "always-ok" || report.Results[2].ID != "always-fail" {
		t.Fatal("检查项顺序或 ID 补全错误")
	}
	if report.Verdict() != StatusFail {
		t.Fatal("存在 fail 时总判定应为 fail")
	}
}

func TestReportTextAndJSON(t *testing.T) {
	report := Report{Results: []Result{
		{ID: "x", Status: StatusWarn, Title: "Title", Detail: "Detail", Advice: "Advice",
			Metrics: map[string]any{"n": 1}},
	}, Warn: 1}
	text := report.Text()
	if !strings.Contains(text, "Title") || !strings.Contains(text, "Advice") ||
		!strings.Contains(text, "Detail") {
		t.Fatalf("文本报告缺少内容: %s", text)
	}
	data, err := report.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("JSON 报告无法解析: %v", err)
	}
	if len(decoded.Results) != 1 || decoded.Results[0].ID != "x" {
		t.Fatalf("JSON 内容错误: %+v", decoded)
	}
}

func TestDefaultChecksNeverPanicOffline(t *testing.T) {
	// 给很短的超时，让所有网络探测快速失败；目的是验证降级路径不 panic、
	// 且每个检查项都返回了非空结论。
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	cfg := config.Default(t.TempDir())
	report := NewRegistry().Run(ctx, Env{
		DataDir: cfg.Download.Dir,
		Config:  cfg,
		Runtime: func() *downloader.NetSnapshot { return &downloader.NetSnapshot{} },
		Tasks:   func() (int, int) { return 0, 0 },
	})
	if len(report.Results) != len(DefaultChecks()) {
		t.Fatalf("应有 %d 项检查，得到 %d", len(DefaultChecks()), len(report.Results))
	}
	for _, res := range report.Results {
		if res.Title == "" || res.Detail == "" {
			t.Errorf("检查项 %s 缺少结论文案", res.ID)
		}
	}
}

func TestCheckDataDirReportsWritable(t *testing.T) {
	dir := t.TempDir()
	res := checkDataDir(context.Background(), Env{DataDir: dir})
	if res.Status != StatusOK {
		t.Fatalf("可写目录应判定正常: %+v", res)
	}
	if _, err := json.Marshal(res); err != nil {
		t.Fatalf("结果应可序列化: %v", err)
	}
}

func TestCheckSourcesWarnsWhenEmpty(t *testing.T) {
	cfg := config.FromSettings(map[string]string{
		config.KeyAutoTrackers: "false",
	}, t.TempDir())
	res := checkSources(context.Background(), Env{Config: cfg})
	if res.Status != StatusWarn {
		t.Fatalf("完全依赖 DHT 时应提醒: %+v", res)
	}
}

func TestCheckRuntimeDegradesWithoutSession(t *testing.T) {
	res := checkRuntime(context.Background(), Env{})
	if res.Status != StatusInfo {
		t.Fatalf("没有会话时应降级为信息: %+v", res)
	}
	withSession := checkRuntime(context.Background(), Env{
		Runtime: func() *downloader.NetSnapshot {
			return &downloader.NetSnapshot{Torrents: 2, ActivePeers: 3}
		},
	})
	if withSession.Status != StatusOK {
		t.Fatalf("有活跃 peer 时应正常: %+v", withSession)
	}
}
