package uiapp

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/netboost"
)

// trackerCheckState 保存「检测并清理失效 Tracker」窗口的状态。
// 探测在后台协程跑，结果通过 a.post 回主线程，避免网络等待卡住界面。
type trackerCheckState struct {
	win     *mygo.Window
	results []netboost.ProbeResult
	busy    bool
	message string
	warn    bool // message 是「跳过清理」的提醒而非成功提示
}

// checkTrackers 是设置页按钮的入口：一次点击完成开窗、探测、自动清理。
func (a *app) checkTrackers() {
	a.openTrackerCheck()
	a.runTrackerCheck()
}

func (a *app) openTrackerCheck() {
	if a.trackerCheck.win != nil {
		a.trackerCheck.win.Show()
		a.trackerCheck.win.Focus()
		return
	}
	a.trackerCheck.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           tr("tracker.title"),
		Width:           720,
		Height:          660,
		MinWidth:        560,
		MinHeight:       420,
		StateKey:        "tracker-check",
		DisableMaximize: true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.trackerCheckView),
	})
	a.trackerCheck.win.OnClosed(func() { a.trackerCheck.win = nil })
}

func (a *app) runTrackerCheck() {
	if a.trackerCheck.busy || a.cfg == nil {
		return
	}
	a.trackerCheck.busy = true
	a.trackerCheck.message = ""
	a.redraw()
	// 复制一份清单，后台协程不触碰 a.cfg（避免与界面刷新的数据竞争）。
	list := append([]string(nil), a.cfg.AllTrackers()...)
	go func() {
		results := netboost.ProbeAll(context.Background(), list, netboost.DefaultProbeOptions())
		a.post(func() {
			a.trackerCheck.results = results
			a.trackerCheck.busy = false
			a.applyTrackerCleanup(results)
		})
	}()
}

// applyTrackerCleanup 把「不可达」的项从生效清单里移除：用户自定义的直接删，
// 内置的写入持久化排除表（代码常量不能真删）。是否清理由 netboost.PlanCleanup
// 决定，网络整体异常 / UDP 被限制 / 可用项过少时一律不动，避免误删来源。
func (a *app) applyTrackerCleanup(results []netboost.ProbeResult) {
	dead, reason := netboost.PlanCleanup(results)
	a.trackerCheck.warn = reason != netboost.CleanupReady
	switch reason {
	case netboost.CleanupNetworkDown:
		a.trackerCheck.message = tr("tracker.clean_network")
	case netboost.CleanupUDPBlocked:
		a.trackerCheck.message = tr("tracker.clean_udp")
	case netboost.CleanupTooFew:
		a.trackerCheck.message = tr("tracker.clean_few")
	case netboost.CleanupNoDead:
		a.trackerCheck.message = tr("tracker.clean_none")
	}
	if len(dead) == 0 {
		a.changed()
		return
	}

	deadSet := make(map[string]bool, len(dead))
	for _, item := range dead {
		deadSet[netboost.Normalize(item)] = true
	}
	builtin := make(map[string]bool, len(netboost.DefaultTrackers))
	for _, item := range netboost.DefaultTrackers {
		builtin[netboost.Normalize(item)] = true
	}

	keep := make([]string, 0, len(a.cfg.Network.ExtraTrackers))
	for _, item := range a.cfg.Network.ExtraTrackers {
		if !deadSet[netboost.Normalize(item)] {
			keep = append(keep, item)
		}
	}
	a.cfg.Network.ExtraTrackers = keep
	for _, item := range dead {
		if builtin[netboost.Normalize(item)] {
			a.cfg.Network.DisabledTrackers = append(a.cfg.Network.DisabledTrackers, item)
		}
	}
	a.cfg.Network.DisabledTrackers = netboost.Merge(a.cfg.Network.DisabledTrackers)
	a.saveDownloadPrefs()
	a.changed()
	a.trackerCheck.message = tr("tracker.clean_done", len(dead))
	a.trackerCheck.warn = false
	a.say(a.trackerCheck.message)
}

// restoreTrackers 清空排除表，让全部内置 tracker 重新参与下次检测。
func (a *app) restoreTrackers() {
	if a.cfg == nil {
		return
	}
	a.cfg.Network.DisabledTrackers = nil
	a.saveDownloadPrefs()
	a.changed()
	a.trackerCheck.message = tr("tracker.restore_done")
	a.trackerCheck.warn = false
	a.say(a.trackerCheck.message)
}

func (a *app) trackerCheckView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t, a.settings.Accent)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	c.Root().Background(p.side)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.trackerCheck.win != nil {
			a.trackerCheck.win.Close()
		}
	})

	ui.Column(c).Fill().Padding(22, 26, 20, 26).Gap(11).Children(func() {
		ui.Text(c, tr("tracker.title")).FontSize(18).FontWeight(700)

		ok, dead, slow := 0, 0, 0
		for _, r := range a.trackerCheck.results {
			switch r.State {
			case netboost.ProbeOK:
				ok++
			case netboost.ProbeUnreachable:
				dead++
			default:
				slow++
			}
		}
		if len(a.trackerCheck.results) > 0 {
			ui.Text(c, tr("tracker.summary", len(a.trackerCheck.results), ok, dead, slow)).
				FontSize(12.5).TextColor(p.muted)
		}
		if a.cfg != nil && len(a.cfg.Network.DisabledTrackers) > 0 {
			ui.Text(c, tr("tracker.disabled", len(a.cfg.Network.DisabledTrackers))).
				FontSize(12).TextColor(p.muted)
		}
		if a.trackerCheck.message != "" {
			color := p.text
			if a.trackerCheck.warn {
				color = ui.Hex("#d97706")
			} else {
				color = ui.Hex("#16a34a")
			}
			ui.Text(c, a.trackerCheck.message).FontSize(12.5).TextColor(color).
				LineHeight(1.45).Selectable()
		}

		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c.Key("tracker-rerun"), tr("tracker.rerun")).Clicked() {
				a.runTrackerCheck()
			}
			if ui.Button(c.Key("tracker-restore"), tr("tracker.restore")).Clicked() {
				a.restoreTrackers()
			}
			if ui.Button(c.Key("tracker-close"), tr("tracker.close")).Clicked() {
				if a.trackerCheck.win != nil {
					a.trackerCheck.win.Close()
				}
			}
		})

		ui.Scroll(c).Fill().Gap(7).Children(func() {
			if a.trackerCheck.busy {
				ui.Text(c, tr("tracker.running")).FontSize(13).TextColor(p.muted)
				return
			}
			for _, res := range a.trackerCheck.results {
				trackerProbeRow(c, p, res)
			}
			if len(a.trackerCheck.results) > 0 {
				ui.Text(c, tr("tracker.restart_hint")).FontSize(11.5).
					TextColor(p.faint).LineHeight(1.45).Selectable()
			}
		})
	})
}

func trackerProbeRow(c *ui.Context, p palette, res netboost.ProbeResult) {
	color := ui.Hex("#94a3b8")
	mark := tr("tracker.state_unsupported")
	switch res.State {
	case netboost.ProbeOK:
		color, mark = ui.Hex("#16a34a"), tr("tracker.state_ok")
	case netboost.ProbeUnreachable:
		color, mark = ui.Hex("#dc2626"), tr("tracker.state_unreachable")
	case netboost.ProbeTimeout:
		color, mark = ui.Hex("#d97706"), tr("tracker.state_timeout")
	}
	var parts []string
	if res.Latency > 0 {
		parts = append(parts, fmt.Sprintf("%d ms", res.Latency/time.Millisecond))
	}
	if res.Detail != "" {
		parts = append(parts, res.Detail)
	}
	detail := ""
	for i, part := range parts {
		if i > 0 {
			detail += " · "
		}
		detail += part
	}
	ui.Column(c).Radius(10).Background(p.bg).Border(1, p.hairline).
		Padding(10, 13).Gap(4).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(999).Background(color)
			ui.Text(c, mark).FontSize(11).FontWeight(650).TextColor(color)
		})
		ui.Text(c, res.Tracker).FontSize(12.5).FontWeight(500).Selectable()
		ui.Text(c, detail).FontSize(11.5).TextColor(p.muted).Selectable()
	})
}
