// Package diagnose 提供可插拔的网络自检。
//
// 设计目标：
//   - 扩展性：检查项实现 Check 接口后注册进 Registry 即可，CLI 与桌面界面
//     共用同一份报告；新增语言只需在 locale 里补 "doctor.<id>.*" 文案。
//   - 方便性：一键运行、结果带可操作建议，既能打印成文本也能导出 JSON，
//     界面里可以直接复制整份报告用于反馈问题。
//
// 约定：每个检查项的 i18n key 前缀与其 ID 一致（doctor.<id>.title/detail/advice），
// 且必须是静态字面量，这样 i18n 的源码扫描测试能校验文案完整性。
package diagnose

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mago/internal/config"
	"mago/internal/downloader"
	"mago/internal/i18n"
)

// Status 是检查结论的严重级别。
type Status string

const (
	StatusOK   Status = "ok"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
	StatusInfo Status = "info"
)

// Result 是单个检查项的结论。Metrics 放原始数值，便于 JSON 消费方做判断，
// 不掺任何本地化文案。
type Result struct {
	ID      string         `json:"id"`
	Status  Status         `json:"status"`
	Title   string         `json:"title"`
	Detail  string         `json:"detail"`
	Advice  string         `json:"advice,omitempty"`
	Metrics map[string]any `json:"metrics,omitempty"`
}

// Env 是检查项的运行环境。Runtime / Tasks 是可选的注入点：没有下载会话时
// CLI 传 nil，界面把已运行的 Session 传进来，检查项会自动降级为提示。
type Env struct {
	DataDir string
	Config  *config.Config
	Runtime func() *downloader.NetSnapshot
	Tasks   func() (total, failed int)
}

// Check 是可扩展的检查项接口。
type Check interface {
	ID() string
	Run(ctx context.Context, env Env) Result
}

// CheckFunc 让普通函数也能直接注册，省掉为每个检查项定义结构体。
type CheckFunc struct {
	Name string
	Fn   func(context.Context, Env) Result
}

func (c CheckFunc) ID() string { return c.Name }
func (c CheckFunc) Run(ctx context.Context, env Env) Result {
	return c.Fn(ctx, env)
}

// Report 是一次完整诊断的结果。
type Report struct {
	Results []Result `json:"results"`
	OK      int      `json:"ok"`
	Warn    int      `json:"warn"`
	Fail    int      `json:"fail"`
	Info    int      `json:"info"`
}

// Registry 按顺序保存检查项。
type Registry struct {
	checks []Check
}

// Register 追加检查项。业务方可以在 NewRegistry 之后继续注册自定义检查，
// 不需要改动本包或任何 UI 代码。
func (r *Registry) Register(checks ...Check) {
	r.checks = append(r.checks, checks...)
}

// NewRegistry 返回带全部内置检查项的注册表。
func NewRegistry() *Registry {
	r := &Registry{}
	r.Register(DefaultChecks()...)
	return r
}

const perCheckTimeout = 8 * time.Second

// Run 依次执行检查项；单项超时或被取消时不会拖垮整份报告。
func (r *Registry) Run(ctx context.Context, env Env) Report {
	results := make([]Result, 0, len(r.checks))
	for _, c := range r.checks {
		checkCtx, cancel := context.WithTimeout(ctx, perCheckTimeout)
		res := c.Run(checkCtx, env)
		cancel()
		if res.ID == "" {
			res.ID = c.ID()
		}
		if res.Title == "" {
			res.Title = c.ID()
		}
		results = append(results, res)
	}
	report := Report{Results: results}
	for _, res := range results {
		switch res.Status {
		case StatusOK:
			report.OK++
		case StatusWarn:
			report.Warn++
		case StatusFail:
			report.Fail++
		default:
			report.Info++
		}
	}
	return report
}

// Verdict 返回总体结论：有 fail 为异常，否则有 warn 为提醒，其余正常。
func (r Report) Verdict() Status {
	switch {
	case r.Fail > 0:
		return StatusFail
	case r.Warn > 0:
		return StatusWarn
	default:
		return StatusOK
	}
}

// JSON 输出结构化报告，便于脚本、CI 或后续远程支持消费。
func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// Text 输出人读的报告，界面「复制报告」与 CLI 默认输出共用。
func (r Report) Text() string {
	var b strings.Builder
	b.WriteString(i18n.T("doctor.title"))
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", 40))
	b.WriteString("\n")
	for _, res := range r.Results {
		b.WriteString(fmt.Sprintf("[%s] %s\n", statusLabel(res.Status), res.Title))
		if res.Detail != "" {
			b.WriteString("       " + res.Detail + "\n")
		}
		// 建议只在需要处理的项上出现，避免正常状态被一堆提示淹没。
		if res.Advice != "" && (res.Status == StatusWarn || res.Status == StatusFail) {
			b.WriteString("       " + i18n.T("doctor.advice_prefix") + res.Advice + "\n")
		}
	}
	b.WriteString(strings.Repeat("─", 40))
	b.WriteString("\n")
	b.WriteString(i18n.T("doctor.summary", r.OK, r.Warn, r.Fail))
	b.WriteString("\n")
	return b.String()
}

func statusLabel(s Status) string {
	switch s {
	case StatusOK:
		return i18n.T("doctor.mark_ok")
	case StatusWarn:
		return i18n.T("doctor.mark_warn")
	case StatusFail:
		return i18n.T("doctor.mark_fail")
	default:
		return i18n.T("doctor.mark_info")
	}
}
