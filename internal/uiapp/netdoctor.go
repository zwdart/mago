package uiapp

import (
	"context"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/config"
	"mago/internal/diagnose"
	"mago/internal/downloader"
	"mago/internal/netboost"
)

// netDoctorState 保存网络诊断窗口与最近一次报告。
// 诊断在后台协程执行，结果通过 a.post 回主线程刷新，避免网络探测卡住界面。
type netDoctorState struct {
	win    *mygo.Window
	report *diagnose.Report
	busy   bool
}

func (a *app) openNetworkDoctor() {
	if a.netDoctor.win != nil {
		a.netDoctor.win.Show()
		a.netDoctor.win.Focus()
		return
	}
	a.netDoctor.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           tr("doctor.title"),
		Width:           700,
		Height:          720,
		MinWidth:        560,
		MinHeight:       420,
		StateKey:        "network-doctor",
		DisableMaximize: true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.netDoctorView),
	})
	a.netDoctor.win.OnClosed(func() { a.netDoctor.win = nil })
	a.runNetworkDoctor()
}

// doctorEnv 在主线程把会话快照、任务统计和配置复制出来，
// 后台协程因此不会触碰任何共享状态（避免与界面刷新产生数据竞争）。
func (a *app) doctorEnv() diagnose.Env {
	dataDir, _ := config.DataDir()
	cfgCopy := *config.Default(dataDir)
	if a.cfg != nil {
		cfgCopy = *a.cfg
		cfgCopy.Network.ExtraTrackers = append([]string(nil), a.cfg.Network.ExtraTrackers...)
	}

	total, failed := 0, 0
	if a.st != nil {
		if tasks, err := a.st.List(); err == nil {
			total = len(tasks)
			for _, task := range tasks {
				if task.Error != "" {
					failed++
				}
			}
		}
	}
	var snap *downloader.NetSnapshot
	if a.session != nil {
		s := a.session.Snapshot()
		snap = &s
	}
	return diagnose.Env{
		DataDir: dataDir,
		Config:  &cfgCopy,
		Runtime: func() *downloader.NetSnapshot { return snap },
		Tasks:   func() (int, int) { return total, failed },
	}
}

func (a *app) runNetworkDoctor() {
	if a.netDoctor.busy {
		return
	}
	a.netDoctor.busy = true
	a.redraw()
	env := a.doctorEnv()
	go func() {
		report := diagnose.NewRegistry().Run(context.Background(), env)
		a.post(func() {
			a.netDoctor.report = &report
			a.netDoctor.busy = false
		})
	}()
}

func (a *app) netDoctorView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t, a.settings.Accent)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	c.Root().Background(p.side)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.netDoctor.win != nil {
			a.netDoctor.win.Close()
		}
	})

	ui.Column(c).Fill().Padding(22, 26, 20, 26).Gap(12).Children(func() {
		ui.Text(c, tr("doctor.title")).FontSize(18).FontWeight(700)
		if a.netDoctor.report != nil {
			ui.Text(c, tr("doctor.summary", a.netDoctor.report.OK,
				a.netDoctor.report.Warn, a.netDoctor.report.Fail)).
				FontSize(12).TextColor(p.muted)
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c.Key("doctor-rerun"), tr("doctor.rerun")).Clicked() {
				a.runNetworkDoctor()
			}
			if ui.Button(c.Key("doctor-copy"), tr("doctor.copy")).Clicked() {
				if a.netDoctor.report != nil {
					mygo.Clipboard.WriteText(a.netDoctor.report.Text())
					a.say(tr("doctor.copy_ok"))
				}
			}
			if ui.Button(c.Key("doctor-close"), tr("doctor.close")).Clicked() {
				if a.netDoctor.win != nil {
					a.netDoctor.win.Close()
				}
			}
		})

		ui.Scroll(c).Fill().Gap(8).Children(func() {
			if a.netDoctor.busy {
				ui.Text(c, tr("doctor.running")).FontSize(13).TextColor(p.muted)
				return
			}
			if a.netDoctor.report == nil {
				return
			}
			for _, res := range a.netDoctor.report.Results {
				netDoctorResult(c, p, res)
			}
		})
	})
}

func netDoctorResult(c *ui.Context, p palette, res diagnose.Result) {
	color := ui.Hex("#94a3b8")
	mark := tr("doctor.mark_info")
	switch res.Status {
	case diagnose.StatusOK:
		color, mark = ui.Hex("#16a34a"), tr("doctor.mark_ok")
	case diagnose.StatusWarn:
		color, mark = ui.Hex("#d97706"), tr("doctor.mark_warn")
	case diagnose.StatusFail:
		color, mark = ui.Hex("#dc2626"), tr("doctor.mark_fail")
	}
	ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).
		Padding(12, 14).Gap(5).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(999).Background(color)
			ui.Text(c, mark).FontSize(11).FontWeight(650).TextColor(color)
			ui.Text(c, res.Title).FontSize(13.5).FontWeight(600)
		})
		ui.Text(c, res.Detail).FontSize(12.5).TextColor(p.muted).
			LineHeight(1.45).Selectable()
		if res.Advice != "" && (res.Status == diagnose.StatusWarn || res.Status == diagnose.StatusFail) {
			ui.Text(c, tr("doctor.advice_prefix")+res.Advice).
				FontSize(12).TextColor(p.text).LineHeight(1.45).Selectable()
		}
	})
}

// importTrackers 从用户选择的文本文件读入自定义 tracker 清单。
// 用文件而不是多行输入框，既方便用户维护，也让清单可扩展、可分享。
func (a *app) importTrackers() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.settingsWin,
		Title:  tr("settings.extra_trackers_import"),
	})
	if err != nil || len(paths) == 0 {
		return
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		a.say(tr("settings.trackers_import_fail", err))
		return
	}
	a.cfg.Network.ExtraTrackers = netboost.ParseTrackers(string(data))
	a.saveDownloadPrefs()
	a.changed()
	a.say(tr("settings.trackers_import_ok", len(a.cfg.Network.ExtraTrackers)))
}

func (a *app) clearTrackers() {
	a.cfg.Network.ExtraTrackers = nil
	a.saveDownloadPrefs()
	a.changed()
}

func (a *app) boostSources() {
	if a.session == nil {
		a.say(tr("doctor.boost_none"))
		return
	}
	n := a.session.BoostTrackers()
	if n == 0 {
		a.say(tr("doctor.boost_none"))
		return
	}
	a.say(tr("doctor.boost_ok", n))
}
