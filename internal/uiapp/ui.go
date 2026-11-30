package uiapp

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/format"
	"mago/internal/i18n"
	"mago/internal/store"
)

const (
	sidebarWidth   = 238
	listWidth      = 402
	titleBarHeight = 40
)

func (a *app) view(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteFor(&t, a.settings.Accent)
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.28)
	c.SetTheme(&t)

	a.shortcuts(c)

	ui.Column(c).Fill().Children(func() {
		a.titleBar(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			// 三种布局共用同一套栏位：左侧导航、中间列表、右侧详情。
			// 详情栏隐藏时列表占满剩余宽度，避免右侧留白。
			showSide := a.settings.Layout != layoutListOnly
			showDetail := a.settings.Layout == layoutAll || a.detailOverlay
			if showSide {
				a.sidebarPane(c)
				ui.Box(c).Width(1).FillHeight().Background(p.hairline)
			}
			a.listPane(c, !showDetail)
			if showDetail {
				ui.Box(c).Width(1).FillHeight().Background(p.hairline)
				a.detailPane(c, a.detailOverlay)
			}
		})
	})

	// 有其它弹框时先挂起剪贴板提示，关闭后下一帧自动补弹。
	a.maybeShowClipPrompt()
	a.addDialogView(c)
	a.confirmDialogView(c)
	a.filePickerView(c)
	a.clipPromptView(c)
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
}

func (a *app) shortcuts(c *ui.Context) {
	c.OnShortcut(ui.Cmd, ui.KeyR, a.startAll)
	c.OnShortcut(ui.Cmd, ui.KeyN, a.openAdd)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.searchBox.Focus(c) })
	c.OnShortcut(ui.Cmd, ui.KeyComma, a.openSettings)
	c.OnShortcut(ui.Cmd, ui.KeyO, a.openFolder)
	c.OnShortcut(ui.Cmd, ui.Key1, func() { a.setScope(scopeAll) })
	c.OnShortcut(ui.Cmd, ui.Key2, func() { a.setScope(scopeDownloading) })
	c.OnShortcut(ui.Cmd, ui.Key3, func() { a.setScope(scopeCompleted) })
	c.OnShortcut(ui.Cmd, ui.Key4, func() { a.setScope(scopePaused) })
	c.OnShortcut(ui.Cmd, ui.KeyEqual, func() { a.adjustDetailSize(1) })
	c.OnShortcut(ui.Cmd, ui.KeyMinus, func() { a.adjustDetailSize(-1) })
	if c.Focused(a.searchBox) {
		c.OnShortcut(0, ui.KeyEscape, a.clearSearch)
		return
	}
	c.OnShortcut(0, ui.KeyJ, func() { a.moveSelection(1) })
	c.OnShortcut(0, ui.KeyK, func() { a.moveSelection(-1) })
	c.OnShortcut(0, ui.KeyDown, func() { a.moveSelection(1) })
	c.OnShortcut(0, ui.KeyUp, func() { a.moveSelection(-1) })
	c.OnShortcut(0, ui.KeySpace, a.toggleCurrent)
	c.OnShortcut(0, ui.KeyDelete, a.confirmDeleteCurrent)
	c.OnShortcut(0, ui.KeyEscape, a.clearSearch)
}

func (a *app) openAdd() {
	a.add.open = true
	a.add.magnet = ""
	a.add.err = ""
}

// setLayout 切换三种界面布局；临时详情浮层在切换后复位。
func (a *app) setLayout(v string) {
	switch v {
	case layoutSideList, layoutListOnly, layoutAll:
	default:
		return
	}
	a.settings.Layout = v
	a.detailOverlay = false
	a.changed()
	a.say(tr("toast.layout_changed", layoutLabel(v)))
}

func (a *app) adjustDetailSize(delta int) {
	v := int(a.settings.DetailSize) + delta
	if v < 12 {
		v = 12
	}
	if v > 24 {
		v = 24
	}
	a.settings.DetailSize = float32(v)
	a.changed()
}

func (a *app) moveSelection(delta int) {
	if len(a.tasks) == 0 {
		return
	}
	next := a.selected + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.tasks) {
		next = len(a.tasks) - 1
	}
	a.selected = next
}

func (a *app) toggleCurrent() {
	task := a.currentTask()
	if task == nil {
		return
	}
	if task.Status == store.StatusPaused {
		a.resumeTask(task.InfoHash)
	} else {
		a.pauseTask(task.InfoHash)
	}
}

func (a *app) confirmDeleteCurrent() {
	task := a.currentTask()
	if task == nil {
		return
	}
	a.confirm.open = true
	a.confirm.title = tr("dialog.confirm.remove_title")
	a.confirm.message = tr("dialog.confirm.remove_message")
	a.confirm.action = tr("dialog.confirm.remove_action")
	a.confirm.run = func() { a.deleteTask(task.InfoHash) }
}

func (a *app) titleBar(c *ui.Context) {
	ui.Row(c).Height(titleBarHeight).FillWidth().AlignItems(ui.Center).DragWindow().
		Background(a.pal.side).BorderWidth(0, 0, 1, 0).BorderColor(a.pal.hairline).
		PaddingStart(7).PaddingEnd(7).Gap(2).Children(func() {
		a.titleBrand(c)
		a.titleMenuButton(c, "menu-file", tr("menu.file"), a.menuFile)
		a.titleMenuButton(c, "menu-edit", tr("menu.edit"), a.menuEdit)
		a.titleMenuButton(c, "menu-view", tr("menu.view"), a.menuView)
		a.titleMenuButton(c, "menu-window", tr("menu.window"), a.menuWindow)
		ui.Spacer(c)
		a.windowControls(c)
	})
}

func (a *app) titleBrand(c *ui.Context) {
	p := a.pal
	b := ui.ButtonBase(c.Key("menu-app")).Height(28).PaddingX(8).Gap(7).Radius(7).
		AlignItems(ui.Center).Label("mago").FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 110 * time.Millisecond}))
	b.Children(func() {
		ui.Icon(c, iconMagnet).Size(17, 17).TextColor(p.accent)
		ui.Text(c, "mago").FontSize(13.5).FontWeight(700).TextColor(p.text)
	})
	a.titleMenuPopup(b, a.menuApp)
}

func (a *app) titleMenuButton(c *ui.Context, key, label string, menu *mygo.Menu) {
	p := a.pal
	b := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(9).Radius(7).Label(label).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 110 * time.Millisecond}))
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.text)
	})
	a.titleMenuPopup(b, menu)
}

func (a *app) titleMenuPopup(b ui.Element, menu *mygo.Menu) {
	if !b.Clicked() || a.win == nil || menu == nil {
		return
	}
	if r := b.Bounds(); r.W > 0 {
		menu.PopupAt(a.win, int(r.X), int(r.Y+r.H+4))
	}
}

func (a *app) windowControls(c *ui.Context) {
	maximized := a.win != nil && a.win.IsMaximized()
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		if a.windowButton(c, "window-minimize", iconMinimize, 12, tr("window.minimize"), false).Clicked() {
			if a.win != nil {
				a.win.Minimize()
			}
		}
		icon, label := iconMaximize, tr("window.maximize")
		if maximized {
			icon, label = iconRestore, tr("window.restore")
		}
		max := a.windowButton(c, "window-maximize", icon, 12, label, false)
		if !maximized {
			max = max.MaximizeButton()
		}
		if max.Clicked() {
			if a.win != nil {
				a.win.ToggleMaximize()
			}
		}
		if a.windowButton(c, "window-close", iconX, 12, tr("window.close"), true).Clicked() {
			if a.win != nil {
				a.win.Close()
			}
		}
	})
}

func (a *app) windowButton(c *ui.Context, key string, icon *ui.SVG, size float32, label string, danger bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(30, 30).Center().Radius(8).Label(label).Tooltip(label).FocusRing(false)
	bg := ui.Transparent
	color := a.pal.muted
	if b.Hovered() {
		bg, color = a.pal.hover, a.pal.text
		if danger {
			bg, color = ui.Hex("#e5484d"), ui.Hex("#ffffff")
		}
	}
	b.TextColor(color)
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Icon(c, icon).Size(size, size)
	})
	return b
}

func (a *app) sidebarPane(c *ui.Context) {
	p := a.pal
	ui.Column(c).Width(sidebarWidth).Shrink(0).FillHeight().Background(p.side).Padding(12, 14, 10, 10).Gap(2).Children(func() {
		a.searchField(c)
		ui.Scroll(c.Key("nav")).Grow(1).Margin(0, -6).Padding(0, 6).Gap(1).Children(func() {
			a.smartItem(c, scopeAll, iconInbox, tr("scope.all"), a.counts[scopeAll]+a.counts[scopeDownloading]+a.counts[scopeCompleted]+a.counts[scopePaused])
			a.smartItem(c, scopeDownloading, iconDownload, tr("scope.downloading"), a.counts[scopeDownloading])
			a.smartItem(c, scopeCompleted, iconCheck, tr("scope.completed"), a.counts[scopeCompleted])
			a.smartItem(c, scopePaused, iconPause, tr("scope.paused"), a.counts[scopePaused])
			a.smartItem(c, scopeToday, iconClock, tr("scope.today"), 0)
		})
		ui.Box(c).Height(1).Background(p.hairline).Margin(0, 6)
		ui.Row(c).Height(34).Gap(4).AlignItems(ui.Center).Children(func() {
			if iconButton(c.Key("add-task"), iconPlus, 16, p.muted, tr("sidebar.add_magnet")).Clicked() {
				a.openAdd()
			}
			if iconButton(c.Key("import"), iconImport, 16, p.muted, tr("sidebar.import_list")).Clicked() {
				a.importMagnets()
			}
			if iconButton(c.Key("export"), iconExport, 16, p.muted, tr("sidebar.export_list")).Clicked() {
				a.exportMagnets()
			}
			ui.Spacer(c)
			if iconButton(c.Key("settings"), iconSettings, 16, p.muted, tr("sidebar.settings")).Clicked() {
				a.openSettings()
			}
		})
	})
}

func (a *app) searchField(c *ui.Context) {
	p := a.pal
	ui.Row(c).Height(32).Radius(8).Background(p.bg).Border(1, p.hairline).PaddingX(8).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.faint)
		in := ui.TextInput(c.Key("search"), &a.query).Bind(&a.searchBox).
			Placeholder(tr("search.placeholder")).Label(tr("search.placeholder")).FontSize(12.5).
			BorderWidth(0).Background(ui.Transparent).Grow(1)
		if in.Changed() {
			a.scheduleSearch()
		}
		if in.Submitted() {
			a.submitSearch()
		}
		if a.query != "" {
			if iconButton(c.Key("search-clear"), iconX, 12, p.faint, tr("search.clear")).Clicked() {
				a.clearSearch()
			}
		}
	})
	if c.Focused(a.searchBox) && strings.TrimSpace(a.query) == "" && len(a.history) > 0 {
		ui.Column(c).Margin(0, 2, 0, 4).Gap(0).Children(func() {
			ui.Row(c).Padding(8, 6, 4, 6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("search.recent")).FontSize(10.5).FontWeight(600).TextColor(p.faint).Grow(1)
				if iconButton(c.Key("clear-history"), iconX, 10, p.faint, tr("search.clear_history")).Clicked() {
					a.clearSearchHistory()
				}
			})
			for _, q := range a.history {
				row := ui.ButtonBase(c.Key("history-" + q)).Height(26).PaddingX(8).Gap(7).Radius(6).AlignItems(ui.Center).FocusRing(false).Label(q)
				if row.Hovered() {
					row.Background(p.hover)
				}
				row.Children(func() {
					ui.Icon(c, iconClock).Size(12, 12).TextColor(p.faint)
					ui.Text(c, q).FontSize(12).TextColor(p.muted).SingleLine()
				})
				if row.Clicked() {
					a.query = q
					a.submitSearch()
					a.searchBase = a.scope
					a.scope = scopeSearch
					a.reloadTasks()
				}
			}
		})
	}
}

func (a *app) smartItem(c *ui.Context, kind string, icon *ui.SVG, label string, badge int) {
	p := a.pal
	selected := a.scope == kind
	b := ui.ButtonBase(c.Key("smart-" + label)).Height(32).PaddingX(10).Gap(9).Radius(7).AlignItems(ui.Center).FocusRing(false).Label(label)
	bg := ui.Transparent
	if selected {
		bg = p.accent.Alpha(0.13)
	} else if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 110 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(color)
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.text).Grow(1)
		countBadge(c, badge, p.muted)
	})
	if b.Clicked() {
		a.setScope(kind)
	}
}

func (a *app) listPane(c *ui.Context, flex bool) {
	p := a.pal
	col := ui.Column(c).FillHeight().Background(p.list)
	if flex {
		// 没有详情栏时，列表撑满剩余宽度。
		col.Grow(1).Shrink(1)
	} else {
		col.Width(listWidth).Shrink(0)
	}
	showSide := a.settings.Layout != layoutListOnly
	showDetail := a.settings.Layout == layoutAll || a.detailOverlay
	col.Children(func() {
		ui.Column(c).Padding(18, 16, 10, 14).Gap(8).Children(func() {
			// 隐藏左侧导航时，把搜索、视图切换、添加和设置搬到列表顶部，
			// 保证「仅中间」布局仍然可用（Cmd/Ctrl+F 也能聚焦到这个输入框）。
			if !showSide {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						a.searchField(c)
					})
					scopes := []string{scopeAll, scopeDownloading, scopeCompleted, scopePaused, scopeToday}
					labels := make([]string, len(scopes))
					for i, s := range scopes {
						labels[i] = scopeTitle(s)
					}
					chosen := scopeTitle(a.scope)
					if a.scope == scopeSearch {
						chosen = labels[0]
					}
					if ui.Select(c.Key("scope-picker"), &chosen, labels).Label(tr("list.scope")).Width(120).Changed() {
						for i, label := range labels {
							if label == chosen {
								a.setScope(scopes[i])
							}
						}
					}
					if iconButton(c.Key("list-add"), iconPlus, 15, p.muted, tr("sidebar.add_magnet")).Clicked() {
						a.openAdd()
					}
					if iconButton(c.Key("list-settings"), iconSettings, 15, p.muted, tr("sidebar.settings")).Clicked() {
						a.openSettings()
					}
				})
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				title := scopeTitle(a.scope)
				if a.scope == scopeSearch {
					title = tr("list.search_title", a.query)
				}
				ui.Text(c, title).FontSize(17).FontWeight(700).SingleLine().Grow(1)
				if !showDetail {
					if iconButton(c.Key("show-detail"), iconInfo, 15, p.muted, tr("detail.show_overlay")).Clicked() {
						a.detailOverlay = true
					}
				}
				if iconButton(c.Key("start-all"), iconPlay, 15, p.muted, tr("list.start_all")).Clicked() {
					a.startAll()
				}
				if iconButton(c.Key("pause-all"), iconPause, 15, p.muted, tr("list.pause_all")).Clicked() {
					a.pauseAll()
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, tr("list.count", len(a.tasks))).FontSize(11.5).TextColor(p.faint)
				if !a.lastActivity.IsZero() {
					ui.Text(c, tr("list.last_activity", relativeTime(a.lastActivity))).FontSize(11.5).TextColor(p.faint)
				}
			})
		})
		ui.Box(c).Height(1).Background(p.hairline)

		a.listState.Key = func(i int) any {
			if i >= 0 && i < len(a.tasks) {
				return a.tasks[i].InfoHash
			}
			return i
		}
		a.listState.Selected = &a.selected
		a.listState.Label = func(i int) string {
			if i >= 0 && i < len(a.tasks) {
				return a.tasks[i].Name
			}
			return ""
		}
		if len(a.tasks) == 0 {
			a.emptyList(c)
			return
		}
		// MyGo 会把列表选中行整块刷成主题的 Accent 色。这里只在构建列表
		// 时临时把 Accent 换成很淡的提示色，让选中一眼可见但不刺眼；
		// 其他控件的强调色不受影响。
		base := *c.Theme()
		soft := base
		soft.Accent = p.accent.Alpha(0.14)
		soft.AccentText = p.text
		c.SetTheme(&soft)
		ui.List(c.Key("tasks"), &a.listState, len(a.tasks), func(i int) {
			a.taskRow(c, i)
		}).Grow(1)
		c.SetTheme(&base)
	})
}

func (a *app) emptyList(c *ui.Context) {
	p := a.pal
	ui.Column(c).Grow(1).Center().Padding(30, 20).Gap(10).Children(func() {
		ui.Icon(c, iconMagnet).Size(34, 34).TextColor(p.faint)
		switch a.scope {
		case scopeSearch:
			ui.Text(c, tr("list.empty_search")).FontSize(13).FontWeight(600).TextColor(p.muted)
			ui.Text(c, tr("list.empty_search_hint")).FontSize(12).TextColor(p.faint)
		case scopeDownloading:
			ui.Text(c, tr("list.empty_downloading")).FontSize(13).FontWeight(600).TextColor(p.muted)
			ui.Text(c, tr("list.empty_downloading_hint")).FontSize(12).TextColor(p.faint)
		case scopeCompleted:
			ui.Text(c, tr("list.empty_completed")).FontSize(13).FontWeight(600).TextColor(p.muted)
		default:
			ui.Text(c, tr("list.empty_first")).FontSize(13).FontWeight(600).TextColor(p.muted)
			ui.Text(c, tr("list.empty_first_hint")).FontSize(12).TextColor(p.faint)
			if pillButton(c.Key("empty-add"), iconPlus, tr("sidebar.add_magnet"), p.accent, p.onAccent).Clicked() {
				a.openAdd()
			}
		}
	})
}

func (a *app) statusColor(status string) ui.Color {
	switch status {
	case store.StatusCompleted:
		return ui.Hex("#30a46c")
	case store.StatusPaused:
		return ui.Hex("#8b8b95")
	default:
		return a.pal.accent
	}
}

func (a *app) taskRow(c *ui.Context, i int) {
	p := a.pal
	task := &a.tasks[i]
	b := ui.ButtonBase(c.Key("task-"+task.InfoHash)).Height(88).Padding(12, 14).Gap(10).Radius(0).
		AlignItems(ui.Center).FocusRing(false).Label(task.Name)
	// 左侧细条标识选中，宽度始终保留，避免切换选中时内容左右抖动。
	b.BorderWidth(0, 0, 0, 3)
	if i == a.selected {
		b.BorderColor(p.accent)
	} else {
		b.BorderColor(ui.Transparent)
	}
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconDotFor(task.Status)).Size(10, 10).TextColor(a.statusColor(task.Status))
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, elideFileName(taskName(*task), 44)).FontSize(13).FontWeight(600).SingleLine().Tooltip(taskName(*task))
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				progress := task.Progress
				if progress < 0 {
					progress = 0
				}
				if progress > 100 {
					progress = 100
				}
				ui.Box(c).Width(72).Height(4).Radius(2).Background(p.press).Children(func() {
					ui.Box(c).Width(72 * float32(progress) / 100).Height(4).Radius(2).Background(p.accent)
				})
				ui.Text(c, fmt.Sprintf("%.1f%%", progress)).FontSize(11).FontWeight(600).FontFeatures("tnum").TextColor(p.muted)
				ui.Text(c, a.taskSpeed(*task)).FontSize(11).TextColor(p.muted)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, truncate(task.InfoHash, 12)).FontSize(10.5).TextColor(p.faint)
				ui.Text(c, "·").FontSize(10.5).TextColor(p.faint)
				ui.Text(c, relativeTime(task.AddedAt)).FontSize(10.5).TextColor(p.faint)
			})
		})
	})
	if b.Clicked() {
		a.selected = i
	}
	b.ContextMenu(func(m *ui.Menu) {
		if task.Status == store.StatusPaused {
			if m.Item(tr("context.resume")).Chosen() {
				a.resumeTask(task.InfoHash)
			}
		} else if m.Item(tr("context.pause")).Chosen() {
			a.pauseTask(task.InfoHash)
		}
		if m.Item(tr("context.copy_magnet")).Chosen() {
			a.selected = i
			a.copyMagnet()
		}
		if m.Item(tr("context.open_folder")).Chosen() {
			a.openFolder()
		}
		m.Separator()
		if m.Item(tr("context.remove")).Chosen() {
			a.selected = i
			a.confirmDeleteCurrent()
		}
	})
}

func iconDotFor(status string) *ui.SVG {
	switch status {
	case store.StatusCompleted:
		return iconCheck
	case store.StatusPaused:
		return iconPause
	default:
		return iconDownload
	}
}

func taskName(t store.Task) string {
	if strings.TrimSpace(t.Name) != "" {
		return t.Name
	}
	return format.ShortHash(t.InfoHash)
}

func (a *app) detailPane(c *ui.Context, overlay bool) {
	p := a.pal
	ui.Column(c).Grow(1).Shrink(1).FillHeight().Background(p.bg).Children(func() {
		task := a.currentTask()
		if task == nil {
			ui.Column(c).Grow(1).Center().Padding(30, 20).Gap(12).Children(func() {
				ui.Icon(c, iconMagnet).Size(48, 48).TextColor(p.faint)
				ui.Text(c, tr("detail.choose")).FontSize(15).FontWeight(600).TextColor(p.muted)
				ui.Text(c, tr("detail.choose_hint")).FontSize(12).TextColor(p.faint).TextAlign(ui.Center)
			})
			return
		}
		ui.Scroll(c.Key("detail")).Fill().Padding(24, 28, 34, 28).Children(func() {
			// 整个详情共用一个可选中区域，名称、INFOHASH、时间、磁力链接和
			// 文件列表都可以拖选后右键复制或按 Ctrl/Cmd+C 复制。
			ui.Column(c).Gap(14).Selectable().Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconDotFor(task.Status)).Size(16, 16).TextColor(a.statusColor(task.Status))
					ui.Text(c, taskName(*task)).FontSize(19).FontWeight(700).SingleLine().Grow(1)
					if overlay {
						if iconButton(c.Key("detail-close"), iconX, 15, p.muted, tr("detail.close_overlay")).Clicked() {
							a.detailOverlay = false
						}
					}
					if iconButton(c.Key("detail-copy"), iconCopy, 15, p.muted, tr("detail.copy_magnet")).Clicked() {
						a.copyMagnet()
					}
					if iconButton(c.Key("detail-folder"), iconFolder, 15, p.muted, tr("detail.open_folder")).Clicked() {
						a.openFolder()
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr("detail.status", i18n.Status(task.Status))).FontSize(12).TextColor(p.muted)
					ui.Text(c, "·").FontSize(12).TextColor(p.faint)
					ui.Text(c, fmt.Sprintf("%.2f%%", task.Progress)).FontSize(12).FontWeight(600).TextColor(p.accent)
					ui.Text(c, "·").FontSize(12).TextColor(p.faint)
					ui.Text(c, a.taskSize(*task)).FontSize(12).TextColor(p.muted)
					ui.Text(c, "·").FontSize(12).TextColor(p.faint)
					ui.Text(c, a.taskSpeed(*task)).FontSize(12).TextColor(p.muted)
				})

				progress := task.Progress
				if progress < 0 {
					progress = 0
				}
				if progress > 100 {
					progress = 100
				}
				ui.Box(c).FillWidth().Height(6).Radius(3).Background(p.press).Children(func() {
					ui.Box(c).WidthPercent(float32(progress)).FillHeight().Radius(3).Background(p.accent)
				})
				if task.Error != "" {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(13, 13).TextColor(ui.Hex("#ef4444"))
						ui.Text(c, task.Error).FontSize(12).TextColor(ui.Hex("#ef4444"))
					})
				}

				ui.Row(c).Gap(10).Children(func() {
					if a.session != nil && a.session.Has(task.InfoHash) {
						if pillButton(c.Key("detail-files"), iconFolder, tr("detail.select_files"), p.hover.Over(p.bg), p.text).Clicked() {
							a.openFilePicker(task.InfoHash)
						}
					}
					if task.Status == store.StatusPaused {
						if pillButton(c.Key("detail-resume"), iconPlay, tr("detail.resume"), p.accent, p.onAccent).Clicked() {
							a.resumeTask(task.InfoHash)
						}
					} else if pillButton(c.Key("detail-pause"), iconPause, tr("detail.pause"), p.hover.Over(p.bg), p.text).Clicked() {
						a.pauseTask(task.InfoHash)
					}
					if pillButton(c.Key("detail-remove"), iconTrash, tr("detail.remove"), p.hover.Over(p.bg), p.text).Clicked() {
						a.confirmDeleteCurrent()
					}
				})

				a.detailField(c, tr("detail.infohash"), task.InfoHash)
				a.detailField(c, tr("detail.added"), task.AddedAt.Local().Format("2006-01-02 15:04:05"))
				completed := tr("detail.incomplete")
				if !task.CompletedAt.IsZero() {
					completed = task.CompletedAt.Local().Format("2006-01-02 15:04:05")
				}
				a.detailField(c, tr("detail.completed"), completed)
				a.detailField(c, tr("detail.add_count"), tr("detail.add_count_value", task.AddCount))
				a.detailField(c, tr("detail.peers"), fmt.Sprintf("%d", task.ActivePeers))
				a.detailField(c, tr("detail.magnet"), task.Magnet)

				if strings.TrimSpace(task.Files) != "" {
					ui.Text(c, tr("detail.files")).FontSize(12).FontWeight(650).TextColor(p.muted).Margin(10, 0, 2, 0)
					lines := strings.Split(strings.TrimSpace(task.Files), "\n")
					for i, line := range lines {
						if i >= 100 {
							ui.Text(c, tr("detail.files_more", len(lines)-i)).FontSize(12).TextColor(p.faint)
							break
						}
						ui.Text(c, "• "+line).FontSize(a.settings.DetailSize).TextColor(p.text).LineHeight(1.5)
					}
				}
			})
		})
	})
}

func (a *app) detailField(c *ui.Context, label, value string) {
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(650).TextColor(a.pal.faint)
		ui.Text(c, value).FontSize(a.settings.DetailSize).TextColor(a.pal.text).LineHeight(1.45)
	})
}
