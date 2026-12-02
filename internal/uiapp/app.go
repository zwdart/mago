// Package uiapp 是 mago 的 MyGo 原生桌面界面。
// 它把 SQLite 状态库、BT 下载会话与原生窗口、菜单、托盘和通知接在一起。
package uiapp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/config"
	"mago/internal/downloader"
	"mago/internal/format"
	"mago/internal/i18n"
	"mago/internal/store"
)

const (
	scopeAll         = "all"
	scopeDownloading = "downloading"
	scopeCompleted   = "completed"
	scopePaused      = "paused"
	scopeToday       = "today"
	scopeSearch      = "search"
)

type app struct {
	win         *mygo.Window
	settingsWin *mygo.Window
	tray        *mygo.Tray
	st          *store.Store
	cfg         *config.Config
	session     *downloader.Session
	sessionCtx  context.Context
	sessionStop context.CancelFunc
	settings    settings
	pal         palette

	menuApp    *mygo.Menu
	menuFile   *mygo.Menu
	menuEdit   *mygo.Menu
	menuView   *mygo.Menu
	menuWindow *mygo.Menu

	updates       bool
	canSelfUpdate bool
	quitting      atomic.Bool
	done          chan struct{}
	stopOnce      sync.Once

	scope       string
	tasks       []store.Task
	counts      map[string]int
	selected    int
	listState   ui.ListState
	query       string
	searchBox   ui.Handle
	searchBase  string
	searchTimer *time.Timer
	history     []string

	add          addDialog
	confirm      confirmDialog
	filePicker   filePicker
	netDoctor    netDoctorState
	trackerCheck trackerCheckState
	pendingNew   map[string]bool
	toast        string
	// detailOverlay 为 true 时，即使当前布局不含详情栏也临时显示右侧详情。
	detailOverlay bool

	clipPrompt       clipPrompt
	clipPending      clipMagnet
	lastClipText     string
	lastClipCheck    time.Time
	clipWatchEnabled atomic.Bool

	lastActivity time.Time
}

// Run 启动桌面应用，直到用户退出。
func Run() error {
	// 先按系统语言 / MAGO_LANG 初始化，保证启动阶段的错误对话框也是本地化的。
	i18n.Init("")
	a := &app{
		done:       make(chan struct{}),
		counts:     map[string]int{},
		selected:   -1,
		scope:      scopeAll,
		pendingNew: map[string]bool{},
	}
	a.useUpdater()
	mygo.App.WhenReady(func() {
		// 配置统一保存在界面设置（SQLite settings 表）里，不再读写 config.toml。
		// 只读的安装目录（如 /opt）因此不会触发任何写文件操作。
		dataDir, err := config.DataDir()
		if err != nil {
			mygo.Dialog.Error(tr("dialog.error.startup"), err.Error())
			mygo.App.Quit()
			return
		}
		st, err := store.Open(config.StateDB(dataDir))
		if err != nil {
			mygo.Dialog.Error(tr("dialog.error.store"), err.Error())
			mygo.App.Quit()
			return
		}
		a.st = st
		all, err := st.Settings()
		if err != nil {
			mygo.Dialog.Error(tr("dialog.error.store"), err.Error())
			mygo.App.Quit()
			return
		}
		cfg := config.FromSettings(all, dataDir)
		if config.DevMode() {
			// 开发构建常与正式版同时运行，固定端口会冲突，改用随机端口。
			cfg.Network.ListenPort = 0
		}
		a.cfg = cfg
		a.settings = loadSettings(st)
		// 主题需要主循环就绪后应用；loadSettings 本身保持纯读取。
		a.settings.ApplyAppearance()
		// 桌面端保存的语言偏好优先于系统检测；MAGO_LANG 仍最高优先。
		if a.settings.Language != "" {
			i18n.Init(a.settings.Language)
		}
		if knownScope(a.settings.LastScope) {
			a.scope = a.settings.LastScope
		}
		a.searchBase = a.scope
		if searches, err := st.Searches(); err == nil {
			a.history = searches
		}
		if a.settings.lastActivity > 0 {
			a.lastActivity = time.Unix(a.settings.lastActivity, 0)
		}
		a.reloadTasks()
		a.startSession()

		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:             mygo.App.Name(),
			Width:             1240,
			Height:            800,
			MinWidth:          980,
			MinHeight:         620,
			StateKey:          "main",
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			AutoHideMenuBar:   true,
			TitleBarHeight:    titleBarHeight,
			BackgroundColor:   "light-dark(#ffffff, #131315)",
			Content:           ui.View(a.view),
		})
		a.win.OnClose(a.onClose)
		// 默认的剪贴板提示只在窗口回到前台时触发一次，不做常驻读取。
		a.win.OnFocus(a.checkClipboardOnce)
		a.win.OnShow(a.checkClipboardOnce)
		a.win.OnRestore(a.checkClipboardOnce)
		a.setMenu()
		a.applyTray()
		a.startScheduler()
		// 只有用户显式打开「后台持续监听」时，这个协程才会真正读剪贴板。
		a.startBackgroundWatch()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting.Store(true)
		a.clipWatchEnabled.Store(false)
		if a.st != nil {
			a.saveSettings()
			if a.session != nil {
				a.session.Close()
				a.session = nil
			}
			a.st.Close()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.stopOnce.Do(func() { close(a.done) })
		if a.sessionStop != nil {
			a.sessionStop()
		}
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	return mygo.App.Run()
}

func (a *app) startSession() {
	if a.cfg == nil || a.st == nil || a.session != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	session, err := downloader.New(ctx, a.cfg, a.st)
	if err != nil {
		cancel()
		log.Print(tr("log.session_start_fail", err))
		return
	}
	session.SetObserver(downloader.Observer{
		OnTask: func(t store.Task) {
			a.post(func() {
				a.lastActivity = time.Now()
				for i := range a.tasks {
					if a.tasks[i].InfoHash == t.InfoHash {
						a.tasks[i] = t
						break
					}
				}
				if err := a.st.UpdateProgress(t.InfoHash, t.Name, t.TotalBytes, t.DownloadedBytes,
					t.Progress, t.DownloadRate, t.ActivePeers, t.Error); err != nil {
					log.Print(tr("log.save_progress_fail", format.ShortHash(t.InfoHash), err))
				}
			})
		},
		OnFiles: func(infohash, name string, files []downloader.FileEntry) {
			a.post(func() {
				a.reloadTasks()
				isNew := a.pendingNew[infohash]
				delete(a.pendingNew, infohash)
				// 无论单文件还是多文件，都让用户确认一次（默认全部选中）。
				a.openFilePickerForNew(infohash, name, files, isNew)
			})
		},
		OnComplete: func(infohash, name string) {
			a.post(func() {
				a.notify(tr("notify.complete_title"), name, "download-complete")
				a.reloadTasks()
				a.say(tr("toast.complete", name))
			})
		},
		OnError: func(infohash, message string) {
			a.post(func() {
				if a.filePicker.open && strings.EqualFold(a.filePicker.infohash, infohash) {
					a.filePicker.open = false
				}
				delete(a.pendingNew, infohash)
				a.notify(tr("notify.error_title"), message, "download-error")
				a.reloadTasks()
			})
		},
	})
	a.session = session
	a.sessionCtx = ctx
	a.sessionStop = cancel
	go func() {
		if err := session.RunUI(ctx); err != nil && !a.quitting.Load() {
			log.Print(tr("log.session_exit", err))
		}
	}()
}

func (a *app) post(fn func()) {
	if a.quitting.Load() {
		return
	}
	if a.win == nil {
		fn()
		a.redraw()
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
	if a.netDoctor.win != nil {
		a.netDoctor.win.Invalidate()
	}
	if a.trackerCheck.win != nil {
		a.trackerCheck.win.Invalidate()
	}
}

func (a *app) showMain() {
	if a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
	mygo.App.Focus()
}

func (a *app) onClose(e *mygo.CloseEvent) {
	if a.quitting.Load() {
		return
	}
	if a.canHideToTray() || runtime.GOOS == "darwin" {
		e.PreventDefault()
		a.win.Hide()
		return
	}
	mygo.App.Quit()
}

func (a *app) canHideToTray() bool {
	return a.settings.ShowTray && a.settings.CloseToTray && a.tray != nil
}

func (a *app) say(msg string) {
	a.toast = msg
	a.redraw()
}

func (a *app) notify(title, body, id string) {
	if a.win == nil || a.win.IsFocused() || !notificationsSupported() {
		return
	}
	if strings.HasPrefix(id, "download-error") && !a.settings.NotifyError {
		return
	}
	if strings.HasPrefix(id, "download-complete") && !a.settings.NotifyDone {
		return
	}
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID: id, Title: title, Body: body,
	})
	note.OnClick(a.showMain)
	_ = note.Show()
}

func (a *app) saveSettings() {
	if a.st == nil {
		return
	}
	a.settings.LastScope = a.scope
	a.settings.lastActivity = a.lastActivity.Unix()
	if err := saveSettings(a.st, a.settings); err != nil {
		fmt.Fprintln(os.Stderr, tr("log.save_settings_fail", err))
	}
}

// saveDownloadPrefs 把界面里的下载参数写回 settings 表，与主题、语言等
// 用户设置共用同一套持久化，不再依赖 config.toml。
// 只写界面实际暴露的键，避免开发模式下临时改动的监听端口被保存下来。
func (a *app) saveDownloadPrefs() {
	if a.st == nil || a.cfg == nil {
		return
	}
	keep := map[string]bool{
		config.KeyDownloadDir:      true,
		config.KeyRateLimitKB:      true,
		config.KeyEnableUpload:     true,
		config.KeySaveTorrent:      true,
		config.KeyEnableDHT:        true,
		config.KeyEnablePEX:        true,
		config.KeyEnablePortMap:    true,
		config.KeyAutoTrackers:     true,
		config.KeyMagnetTimeout:    true,
		config.KeyExtraTrackers:    true,
		config.KeyDisabledTrackers: true,
	}
	for k, v := range a.cfg.ToSettings() {
		if !keep[k] {
			continue
		}
		if err := a.st.SetSetting(k, v); err != nil {
			fmt.Fprintln(os.Stderr, tr("log.save_settings_fail", err))
		}
	}
}

func (a *app) changed() {
	if a.st != nil {
		a.saveSettings()
	}
	a.syncClipWatch()
	a.settings.ApplyAppearance()
	a.applyTray()
	a.redraw()
}

// startScheduler 每 30 秒检查一次是否需要自动重试超时的任务。
func (a *app) startScheduler() {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-a.done:
				return
			case <-t.C:
				a.post(func() {
					if a.quitting.Load() || a.settings.AutoRetryMin <= 0 || a.lastActivity.IsZero() {
						return
					}
					if time.Since(a.lastActivity) < time.Duration(a.settings.AutoRetryMin)*time.Minute {
						return
					}
					a.retryStalled()
				})
			}
		}
	}()
}

func (a *app) retryStalled() {
	if a.session == nil {
		a.startSession()
	}
	if a.session == nil || a.st == nil {
		return
	}
	tasks, err := a.st.ListByStatus(store.StatusDownloading)
	if err != nil {
		return
	}
	retried := 0
	for _, task := range tasks {
		if task.Error == "" || a.session.Has(task.InfoHash) {
			continue
		}
		a.session.Remove(task.InfoHash)
		if err := a.session.Add(task); err == nil {
			retried++
		}
	}
	if retried > 0 {
		a.say(tr("toast.retry", retried))
	}
}

func (a *app) reloadTasks() {
	if a.st == nil {
		return
	}
	if counts, err := a.st.Counts(); err == nil {
		a.counts = counts
	}
	var tasks []store.Task
	var err error
	switch a.scope {
	case scopeDownloading, scopeCompleted, scopePaused:
		tasks, err = a.st.ListByStatus(a.scope)
	case scopeToday:
		tasks, err = a.st.ListHistory()
		today := time.Now().Truncate(24 * time.Hour)
		filtered := tasks[:0]
		for _, t := range tasks {
			if t.AddedAt.After(today) {
				filtered = append(filtered, t)
			}
		}
		tasks = filtered
	case scopeSearch:
		tasks, err = a.st.Search(a.query)
	default:
		tasks, err = a.st.ListHistory()
	}
	if err != nil {
		a.say(tr("toast.load_fail", err))
		return
	}
	a.tasks = tasks
	if a.selected >= len(a.tasks) {
		a.selected = len(a.tasks) - 1
	}
	if a.selected < 0 && len(a.tasks) > 0 {
		a.selected = 0
	}
}

func (a *app) setScope(next string) {
	if a.scope != scopeSearch {
		a.searchBase = a.scope
	}
	a.scope = next
	a.query = ""
	a.selected = -1
	a.reloadTasks()
	a.saveSettings()
}

func (a *app) scheduleSearch() {
	if a.searchTimer != nil {
		a.searchTimer.Stop()
	}
	a.searchTimer = time.AfterFunc(220*time.Millisecond, func() {
		a.post(func() {
			q := strings.TrimSpace(a.query)
			if q == "" {
				a.scope = a.searchBase
			} else {
				if a.scope != scopeSearch {
					a.searchBase = a.scope
				}
				a.scope = scopeSearch
			}
			a.reloadTasks()
		})
	})
}

func (a *app) submitSearch() {
	q := strings.TrimSpace(a.query)
	if q == "" {
		return
	}
	if a.st != nil {
		_ = a.st.AddSearch(q)
	}
	if searches, err := a.st.Searches(); err == nil {
		a.history = searches
	}
}

func (a *app) clearSearch() {
	a.query = ""
	a.scope = a.searchBase
	a.reloadTasks()
}

func (a *app) currentTask() *store.Task {
	if a.selected < 0 || a.selected >= len(a.tasks) {
		return nil
	}
	return &a.tasks[a.selected]
}

func (a *app) addMagnet(raw string) error {
	magnet, err := metainfo.ParseMagnetUri(strings.TrimSpace(raw))
	if err != nil {
		return errors.New(tr("dialog.add.invalid", err))
	}
	// 手动添加 / 剪贴板确认添加后都记入去重，避免同一个链接被再次询问。
	a.lastClipText = strings.TrimSpace(raw)
	a.clipPending = clipMagnet{}
	infohash := magnet.InfoHash.HexString()
	existing, err := a.st.Get(infohash)
	existed := err == nil
	if err != nil && !errors.Is(err, store.ErrTaskNotFound) {
		return err
	}
	task := store.Task{
		InfoHash: infohash,
		Magnet:   strings.TrimSpace(raw),
		Status:   store.StatusDownloading,
		Name:     magnet.DisplayName,
	}
	if a.pendingNew == nil {
		a.pendingNew = map[string]bool{}
	}
	a.pendingNew[infohash] = !existed
	if err := a.st.Upsert(task); err != nil {
		delete(a.pendingNew, infohash)
		return err
	}
	if a.session != nil {
		if err := a.session.AddPending(task); err != nil {
			delete(a.pendingNew, infohash)
			return err
		}
	} else {
		delete(a.pendingNew, infohash)
	}
	a.reloadTasks()
	if existed {
		if existing.CompletedAt.IsZero() {
			return errors.New(tr("toast.duplicate_history"))
		}
		return errors.New(tr("toast.duplicate_completed"))
	}
	return nil
}

func (a *app) pauseTask(infohash string) {
	if err := a.st.SetStatus(infohash, store.StatusPaused); err != nil {
		a.say(err.Error())
		return
	}
	if a.session != nil {
		a.session.Remove(infohash)
	}
	a.reloadTasks()
	a.say(tr("toast.paused"))
}

func (a *app) resumeTask(infohash string) {
	task, err := a.st.Get(infohash)
	if err != nil {
		a.say(err.Error())
		return
	}
	if err := a.st.SetStatus(infohash, store.StatusDownloading); err != nil {
		a.say(err.Error())
		return
	}
	if a.session != nil {
		_ = a.session.Add(task)
	}
	a.reloadTasks()
	a.say(tr("toast.resumed"))
}

func (a *app) deleteTask(infohash string) {
	if err := a.st.Delete(infohash); err != nil {
		a.say(err.Error())
		return
	}
	if a.session != nil {
		a.session.Remove(infohash)
	}
	a.reloadTasks()
	a.say(tr("toast.deleted"))
}

func (a *app) startAll() {
	tasks, err := a.st.ListByStatus(store.StatusDownloading)
	if err != nil {
		a.say(err.Error())
		return
	}
	if a.session == nil {
		a.startSession()
	}
	if a.session == nil {
		return
	}
	n := 0
	for _, task := range tasks {
		if a.session.Has(task.InfoHash) {
			continue
		}
		if err := a.session.Add(task); err == nil {
			n++
		}
	}
	a.say(tr("toast.started_n", n))
}

func (a *app) pauseAll() {
	tasks, err := a.st.ListByStatus(store.StatusDownloading)
	if err != nil {
		a.say(err.Error())
		return
	}
	for _, task := range tasks {
		_ = a.st.SetStatus(task.InfoHash, store.StatusPaused)
		if a.session != nil {
			a.session.Remove(task.InfoHash)
		}
	}
	a.reloadTasks()
	a.say(tr("toast.paused_n", len(tasks)))
}

func (a *app) copyMagnet() {
	task := a.currentTask()
	if task == nil {
		return
	}
	mygo.Clipboard.WriteText(task.Magnet)
	// 应用自己写入的磁力链接不触发监听弹框。
	a.lastClipText = strings.TrimSpace(task.Magnet)
	a.say(tr("toast.copied"))
}

func (a *app) openFolder() {
	dir := ""
	if a.cfg != nil {
		dir = a.cfg.Download.Dir
	}
	if dir == "" {
		return
	}
	if err := mygo.Shell.OpenExternal("file://" + filepath.ToSlash(dir)); err != nil {
		a.say(tr("toast.folder_fail"))
	}
}

func (a *app) vacuum() {
	if err := a.st.Vacuum(); err != nil {
		a.say(err.Error())
		return
	}
	a.say(tr("toast.vacuum"))
}

func (a *app) clearSearchHistory() {
	if err := a.st.ClearSearches(); err != nil {
		a.say(err.Error())
		return
	}
	a.history = nil
	a.redraw()
}

func (a *app) taskSize(task store.Task) string {
	if task.TotalBytes <= 0 {
		return tr("detail.wait_metadata")
	}
	return fmt.Sprintf("%s / %s", format.HumanBytes(task.DownloadedBytes), format.HumanBytes(task.TotalBytes))
}

func (a *app) taskSpeed(task store.Task) string {
	if task.DownloadRate <= 0 {
		return "0 B/s"
	}
	return format.HumanBytes(int64(task.DownloadRate)) + "/s"
}
