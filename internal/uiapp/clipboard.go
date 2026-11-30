package uiapp

import (
	"regexp"
	"strings"
	"time"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/format"
)

// 剪贴板提示有两种触发方式：
//  1. 默认（轻量）：窗口获得焦点 / 从托盘恢复 / 首次打开时读取一次；
//  2. 可选（后台持续监听，默认关闭）：后台协程每秒读一次，
//     应用隐藏到托盘时也能提示，代价是常驻读取剪贴板。
//
// 两种方式共用后面的弹框、去重与设置逻辑。
const clipboardPollInterval = time.Second

// focusCheckThrottle 合并 focus / show / restore 这类会连续触发的窗口事件，
// 避免一次切换窗口重复读剪贴板。
const focusCheckThrottle = 400 * time.Millisecond

type clipMagnet struct {
	magnet string
	name   string
}

type clipPrompt struct {
	open   bool
	magnet string
	name   string
}

// magnetPattern 只匹配 URI 合法字符，避免把后面紧跟的中文、引号或 HTML
// 标签一起吞进来；候选链接还会再交给 ParseMagnetUri 做最终校验。
var magnetPattern = regexp.MustCompile(`(?i)magnet:\?[A-Za-z0-9\-._~:/?#\[\]@!$&()*+,;=%]+`)

// canonicalMagnet 把 scheme 规范成小写：部分网页会把前缀写成 MAGNET:，
// 而 ParseMagnetUri 只接受小写 scheme。
func canonicalMagnet(raw string) string {
	const prefix = "magnet:?"
	if len(raw) >= len(prefix) && strings.EqualFold(raw[:len(prefix)], prefix) {
		return prefix + raw[len(prefix):]
	}
	return raw
}

// extractMagnet 从一段文本里找出第一个合法的磁力链接。
// 剪贴板可能包含整段网页文字、多个链接或前后空白，这里统一取第一个有效项，
// 避免一次弹出多个文件选择框互相覆盖（a.filePicker 是单实例状态）。
func extractMagnet(text string) (clipMagnet, bool) {
	for _, raw := range magnetPattern.FindAllString(text, -1) {
		candidate := canonicalMagnet(strings.TrimRight(raw, ".,;:!?)]}>,。，；：！？）】」』"))
		m, err := metainfo.ParseMagnetUri(candidate)
		if err != nil {
			continue
		}
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = format.ShortHash(m.InfoHash.HexString())
		}
		return clipMagnet{magnet: candidate, name: name}, true
	}
	return clipMagnet{}, false
}

// syncClipWatch 让后台协程读到最新的开关状态（避免直接跨线程读 settings）。
// 只有「总开关 + 后台监听」同时打开才会真正轮询。
func (a *app) syncClipWatch() {
	a.clipWatchEnabled.Store(a.settings.WatchClipboard && a.settings.WatchClipboardBg && !a.quitting.Load())
}

// startBackgroundWatch 启动可选的常驻轮询。默认关闭时协程每秒只做一次
// 原子读，不碰剪贴板；用户在设置里打开后立即生效，无需重启。
func (a *app) startBackgroundWatch() {
	a.syncClipWatch()
	go func() {
		t := time.NewTicker(clipboardPollInterval)
		defer t.Stop()
		for {
			select {
			case <-a.done:
				return
			case <-t.C:
				if !a.clipWatchEnabled.Load() {
					continue
				}
				text := strings.TrimSpace(mygo.Clipboard.ReadText())
				// 所有状态判断与修改都回到主线程，避免与 UI 形成数据竞争。
				a.post(func() { a.onClipboardText(text) })
			}
		}
	}()
}

// checkClipboardOnce 是默认的轻量触发：窗口回到前台时读一次剪贴板。
// 读操作放到协程里，因为 MyGo 的 Clipboard.ReadText 会同步调度回主线程，
// 直接在焦点回调里调用会让窗口焦点切换多等一小段。
func (a *app) checkClipboardOnce() {
	if a.quitting.Load() || !a.settings.WatchClipboard {
		return
	}
	if !a.lastClipCheck.IsZero() && time.Since(a.lastClipCheck) < focusCheckThrottle {
		return
	}
	a.lastClipCheck = time.Now()
	go func() {
		text := strings.TrimSpace(mygo.Clipboard.ReadText())
		a.post(func() { a.onClipboardText(text) })
	}()
}

// addFromClipboard 是手动入口（菜单 / 托盘）：不弹确认框，直接把剪贴板里的
// 磁力链接加入任务。用于窗口已经在前台、焦点事件不会再触发的场景。
func (a *app) addFromClipboard() {
	go func() {
		text := strings.TrimSpace(mygo.Clipboard.ReadText())
		a.post(func() {
			if a.quitting.Load() {
				return
			}
			info, ok := extractMagnet(text)
			if !ok {
				a.say(tr("toast.clipboard_none"))
				return
			}
			if err := a.addMagnet(info.magnet); err != nil {
				a.say(err.Error())
				return
			}
			a.say(tr("toast.clipboard_added"))
		})
	}()
}

// onClipboardText 只在主线程调用。
func (a *app) onClipboardText(text string) {
	if a.quitting.Load() || !a.settings.WatchClipboard {
		return
	}
	// 内容没变化就不重复处理：同一条链接不会反复弹框，
	// 应用内「复制磁力」写入的内容也会被这里吃掉。
	if text == a.lastClipText {
		return
	}
	a.lastClipText = text
	if text == "" {
		return
	}
	info, ok := extractMagnet(text)
	if !ok {
		return
	}
	a.clipPending = info
	a.maybeShowClipPrompt()
}

// maybeShowClipPrompt 在没有其它弹框时才真正弹出；否则保留 pending，
// 等其它弹框关闭后的下一帧自动补弹。
func (a *app) maybeShowClipPrompt() {
	if a.clipPending.magnet == "" || a.clipPrompt.open {
		return
	}
	if a.add.open || a.confirm.open || a.filePicker.open || a.settingsWin != nil {
		return
	}
	a.clipPrompt = clipPrompt{open: true, magnet: a.clipPending.magnet, name: a.clipPending.name}
	a.clipPending = clipMagnet{}
	a.redraw()
}

func (a *app) clipPromptView(c *ui.Context) {
	p := a.pal
	d := &a.clipPrompt
	// 用户此时又打开了「添加磁力」等弹框：把当前提示退回 pending，避免叠框。
	if d.open && (a.add.open || a.confirm.open || a.filePicker.open) {
		a.clipPending = clipMagnet{magnet: d.magnet, name: d.name}
		d.open = false
	}
	ui.DialogBase(c.Key("clip-dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.34))
		panel.Width(480).Padding(24).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconDownload).Size(18, 18).TextColor(p.accent)
			ui.Text(c, tr("clip.title")).FontSize(17).FontWeight(700)
		})
		ui.Text(c, tr("clip.hint")).FontSize(12.5).TextColor(p.muted).LineHeight(1.45)

		// 名称与链接都可选中复制，长文本中间省略但保留后缀/关键尾部。
		ui.Column(c).Padding(12, 14).Radius(10).Background(p.list).
			Border(1, p.hairline).Gap(6).Selectable().Children(func() {
			// 宽度要小于卡片实际可用宽度，否则 SingleLine 会再做一次
			// 尾部省略，把刚保留下来的扩展名重新切掉。
			ui.Text(c, elideFileName(d.name, 52)).FontSize(13).FontWeight(600).
				SingleLine().Tooltip(d.name)
			ui.Text(c, elideMiddle(d.magnet, 60)).FontSize(11).TextColor(p.faint).
				SingleLine().Tooltip(d.magnet)
		})

		ui.Row(c).Gap(8).Justify(ui.End).Margin(6, 0, 0, 0).Children(func() {
			if pillButton(c.Key("clip-ignore"), nil, tr("clip.ignore"), p.hover.Over(p.bg), p.text).Clicked() {
				a.dismissClipPrompt(false)
			}
			if pillButton(c.Key("clip-disable"), nil, tr("clip.disable"), p.hover.Over(p.bg), p.text).Clicked() {
				a.dismissClipPrompt(true)
			}
			if pillButton(c.Key("clip-download"), iconDownload, tr("common.start_download"), p.accent, p.onAccent).Clicked() {
				a.acceptClipPrompt()
			}
		})
	})
}

func (a *app) acceptClipPrompt() {
	magnet := a.clipPrompt.magnet
	a.clipPrompt.open = false
	if err := a.addMagnet(magnet); err != nil {
		a.say(err.Error())
		return
	}
	a.say(tr("toast.clipboard_added"))
}

func (a *app) dismissClipPrompt(disable bool) {
	a.clipPrompt.open = false
	if !disable {
		return
	}
	// 关掉总开关时顺带清掉后台监听，避免以后重新打开提示时
	// 悄悄恢复常驻读取剪贴板。
	a.settings.WatchClipboard = false
	a.settings.WatchClipboardBg = false
	a.changed()
	a.say(tr("toast.clipboard_off"))
}
