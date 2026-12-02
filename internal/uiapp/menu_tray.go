package uiapp

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

//go:embed tray/tray.png
var trayColor []byte

//go:embed tray/tray-template.png
var trayTemplate []byte

func (a *app) setMenu() {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	name := mygo.App.Name()
	appItems := []*mygo.MenuItem{
		{Role: mygo.RoleAbout, Label: tr("menu.about", name)},
		{Label: tr("menu.check_updates"), Click: run(a.checkUpdates)},
		mygo.Separator(),
		{Label: tr("menu.settings"), Accelerator: "CmdOrCtrl+,", Click: run(a.openSettings)},
		mygo.Separator(),
	}
	if runtime.GOOS == "darwin" {
		appItems = append(appItems,
			&mygo.MenuItem{Role: mygo.RoleServices, Label: tr("menu.services")},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide, Label: tr("menu.hide", name)},
			&mygo.MenuItem{Role: mygo.RoleHideOthers, Label: tr("menu.hide_others")},
			&mygo.MenuItem{Role: mygo.RoleUnhide, Label: tr("menu.unhide")},
			mygo.Separator(),
		)
	}
	appItems = append(appItems, &mygo.MenuItem{Role: mygo.RoleQuit, Label: tr("menu.quit", name)})

	fileItems := []*mygo.MenuItem{
		{Label: tr("menu.add_magnet"), Accelerator: "CmdOrCtrl+N", Click: run(func() {
			a.showMain()
			a.openAdd()
		})},
		{Label: tr("menu.clip_add"), Accelerator: "CmdOrCtrl+Shift+M", Click: run(a.addFromClipboard)},
		mygo.Separator(),
		{Label: tr("menu.start_all"), Accelerator: "CmdOrCtrl+R", Click: run(a.startAll)},
		{Label: tr("menu.pause_all"), Click: run(a.pauseAll)},
		mygo.Separator(),
		{Label: tr("menu.import"), Click: run(a.importMagnets)},
		{Label: tr("menu.export"), Click: run(a.exportMagnets)},
		{Label: tr("menu.open_folder"), Accelerator: "CmdOrCtrl+O", Click: run(a.openFolder)},
	}
	editItems := []*mygo.MenuItem{
		{Role: mygo.RoleUndo, Label: tr("menu.undo")},
		{Role: mygo.RoleRedo, Label: tr("menu.redo")},
		mygo.Separator(),
		{Role: mygo.RoleCut, Label: tr("menu.cut")},
		{Role: mygo.RoleCopy, Label: tr("menu.copy")},
		{Role: mygo.RolePaste, Label: tr("menu.paste")},
		{Role: mygo.RoleSelectAll, Label: tr("menu.select_all")},
		mygo.Separator(),
		{Label: tr("context.copy_magnet"), Click: run(a.copyMagnet)},
	}
	layoutSub := make([]*mygo.MenuItem, 0, len(layoutOptions))
	for _, l := range layoutOptions {
		l := l
		layoutSub = append(layoutSub, &mygo.MenuItem{
			Label: layoutLabel(l),
			Click: run(func() { a.setLayout(l) }),
		})
	}
	viewItems := []*mygo.MenuItem{
		{Label: tr("scope.all"), Accelerator: "CmdOrCtrl+1", Click: run(func() { a.setScope(scopeAll) })},
		{Label: tr("scope.downloading"), Accelerator: "CmdOrCtrl+2", Click: run(func() { a.setScope(scopeDownloading) })},
		{Label: tr("scope.completed"), Accelerator: "CmdOrCtrl+3", Click: run(func() { a.setScope(scopeCompleted) })},
		{Label: tr("scope.paused"), Accelerator: "CmdOrCtrl+4", Click: run(func() { a.setScope(scopePaused) })},
		mygo.Separator(),
		{Label: tr("menu.search"), Accelerator: "CmdOrCtrl+F", Click: run(func() {
			a.showMain()
			if a.win != nil {
				a.win.Update(func() { a.searchBox.Focus() })
			}
		})},
		mygo.Separator(),
		{Label: tr("menu.increase_size"), Accelerator: "CmdOrCtrl+=", Click: run(func() { a.adjustDetailSize(1) })},
		{Label: tr("menu.decrease_size"), Accelerator: "CmdOrCtrl+-", Click: run(func() { a.adjustDetailSize(-1) })},
		mygo.Separator(),
		{Label: tr("menu.layout"), Submenu: layoutSub},
		mygo.Separator(),
		{Label: tr("menu.network_doctor"), Click: run(a.openNetworkDoctor)},
	}
	windowItems := []*mygo.MenuItem{
		{Role: mygo.RoleMinimize, Label: tr("menu.minimize")},
		{Role: mygo.RoleZoom, Label: tr("menu.zoom")},
		{Role: mygo.RoleClose, Label: tr("menu.close")},
		mygo.Separator(),
		{Label: name, Accelerator: "CmdOrCtrl+0", Click: run(a.showMain)},
		{Role: mygo.RoleFront, Label: tr("menu.front")},
	}

	a.menuApp = mygo.NewMenu(appItems)
	a.menuFile = mygo.NewMenu(fileItems)
	a.menuEdit = mygo.NewMenu(editItems)
	a.menuView = mygo.NewMenu(viewItems)
	a.menuWindow = mygo.NewMenu(windowItems)

	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: name, Submenu: appItems},
		{Label: tr("menu.file"), Submenu: fileItems},
		{Label: tr("menu.edit"), Submenu: editItems},
		{Label: tr("menu.view"), Submenu: viewItems},
		{Label: tr("menu.window"), Submenu: windowItems},
	}))
}

func (a *app) applyTray() {
	if a.settings.ShowTray && a.tray == nil {
		icon, template := trayColor, false
		if runtime.GOOS == "darwin" {
			icon, template = trayTemplate, true
		}
		t, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "mago",
			Icon:           icon,
			IconIsTemplate: template,
			ToolTip:        mygo.App.Name(),
			Menu:           a.trayMenu(),
		})
		if err != nil {
			log.Print(tr("log.tray", err))
			return
		}
		t.OnClick(a.showMain)
		a.tray = t
		return
	}
	if a.settings.ShowTray && a.tray != nil {
		// 托盘菜单是静态快照，设置变化后重建，复选框状态才会同步。
		a.tray.SetMenu(a.trayMenu())
		return
	}
	if !a.settings.ShowTray && a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

func (a *app) trayMenu() *mygo.Menu {
	name := mygo.App.Name()
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: tr("tray.open", name), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		mygo.Separator(),
		{Label: tr("menu.start_all"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.startAll()
			a.redraw()
		}},
		{Label: tr("menu.pause_all"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.pauseAll()
			a.redraw()
		}},
		mygo.Separator(),
		{Label: tr("menu.clip_add"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.addFromClipboard()
		}},
		{
			Label:   tr("settings.clipboard_prompt"),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.settings.WatchClipboard,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				// 原生 checkbox 已自行切换状态；这里不重建菜单，避免在点击
				// 回调中替换掉正在使用的菜单快照。设置界面切换时才会重建。
				a.settings.WatchClipboard = item.Checked
				a.saveSettings()
				a.syncClipWatch()
				a.redraw()
			},
		},
		mygo.Separator(),
		{Label: tr("menu.settings"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMain()
			mygo.App.Focus()
			a.openSettings()
		}},
		{Label: tr("menu.check_updates"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMain()
			mygo.App.Focus()
			a.checkUpdates()
		}},
		mygo.Separator(),
		{Label: tr("tray.quit", name), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
}
