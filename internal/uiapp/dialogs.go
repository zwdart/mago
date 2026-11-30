package uiapp

import (
	"strings"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/egoist/mygo/ui"
)

type addDialog struct {
	open   bool
	magnet string
	err    string
}

type confirmDialog struct {
	open    bool
	title   string
	message string
	action  string
	run     func()
}

func (a *app) addDialogView(c *ui.Context) {
	p := a.pal
	d := &a.add
	ui.DialogBase(c.Key("add-magnet-dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.34))
		panel.Width(470).Padding(24).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		ui.Text(c, tr("dialog.add.title")).FontSize(17).FontWeight(700)
		ui.Text(c, tr("dialog.add.hint")).
			FontSize(12.5).TextColor(p.muted).LineHeight(1.45)
		in := ui.TextInput(c.Key("add-magnet"), &d.magnet).Placeholder("magnet:?xt=urn:btih:...&dn=name").
			Label(tr("dialog.add.label")).FontSize(14).AutoFocus()
		if in.Submitted() {
			a.submitAdd()
		}
		if d.err != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAlert).Size(13, 13).TextColor(ui.Hex("#ef4444"))
				ui.Text(c, d.err).FontSize(12).TextColor(ui.Hex("#ef4444"))
			})
		}
		ui.Row(c).Gap(10).Justify(ui.End).Margin(6, 0, 0, 0).Children(func() {
			if pillButton(c.Key("add-cancel"), nil, tr("common.cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				d.open = false
			}
			if pillButton(c.Key("add-ok"), nil, tr("common.start_download"), p.accent, p.onAccent).Clicked() {
				a.submitAdd()
			}
		})
	})
}

func (a *app) submitAdd() {
	d := &a.add
	value := strings.TrimSpace(d.magnet)
	if value == "" {
		d.err = tr("dialog.add.empty")
		return
	}
	// 先校验链接格式，避免依赖错误文本做判断（切换语言后依然可靠）。
	if _, err := metainfo.ParseMagnetUri(value); err != nil {
		d.err = tr("dialog.add.invalid", err)
		return
	}
	err := a.addMagnet(value)
	d.open = false
	if err != nil {
		a.say(err.Error())
		return
	}
	a.say(tr("dialog.add.added"))
}

func (a *app) confirmDialogView(c *ui.Context) {
	p := a.pal
	d := &a.confirm
	ui.DialogBase(c.Key("confirm-dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.34))
		panel.Width(398).Padding(24).Radius(18).Gap(10).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		ui.Text(c, d.title).FontSize(17).FontWeight(700)
		ui.Text(c, d.message).FontSize(13).TextColor(p.muted).LineHeight(1.5)
		ui.Row(c).Gap(10).Justify(ui.End).Margin(10, 0, 0, 0).Children(func() {
			if pillButton(c.Key("confirm-cancel"), nil, tr("common.cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				d.open = false
			}
			label := d.action
			if label == "" {
				label = tr("common.ok")
			}
			if pillButton(c.Key("confirm-ok"), nil, label, ui.Hex("#dc2626"), ui.Hex("#ffffff")).Clicked() {
				run := d.run
				d.open = false
				d.run = nil
				if run != nil {
					run()
				}
			}
		})
	})
}
