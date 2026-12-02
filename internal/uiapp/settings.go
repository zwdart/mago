package uiapp

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/i18n"
)

func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           tr("settings.title"),
		Width:           620,
		Height:          760,
		MinWidth:        520,
		MinHeight:       460,
		StateKey:        "settings",
		DisableMaximize: true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() { a.settingsWin = nil })
}

func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t, a.settings.Accent)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	c.Root().Background(p.side)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	s := &a.settings

	ui.Scroll(c).Fill().Padding(26, 30, 34, 30).Gap(8).Children(func() {
		group := func(title string, rows func()) {
			ui.Text(c, title).FontSize(12).FontWeight(650).TextColor(p.muted).Margin(14, 4, 4, 4)
			ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
		}
		row := func(label, desc string, control func()) {
			ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(500)
					if desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
				control()
			})
		}

		group(tr("settings.group.appearance"), func() {
			row(tr("settings.language"), tr("settings.language_desc"), func() {
				langs := i18n.Languages()
				codes := make([]string, len(langs))
				labels := make([]string, len(langs))
				chosen := ""
				for i, l := range langs {
					codes[i], labels[i] = l.Code, l.Name
					if l.Code == i18n.Current() {
						chosen = l.Name
					}
				}
				if chosen == "" {
					chosen = labels[0]
				}
				if ui.Select(c.Key("language"), &chosen, labels).Label(tr("settings.language")).Width(180).Changed() {
					for i, label := range labels {
						if label == chosen {
							a.applyLanguage(codes[i])
						}
					}
				}
			})
			row(tr("settings.appearance"), tr("settings.appearance_desc"), func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				if ui.Segmented(c.Key("appearance"), &i,
					tr("settings.appearance_system"), tr("settings.appearance_light"), tr("settings.appearance_dark")).Changed() {
					s.Appearance = modes[i]
					a.changed()
				}
			})
			row(tr("settings.accent"), tr("settings.accent_desc"), func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					for _, name := range accentNames {
						name := name
						color, _ := accentColor(name, t.Dark)
						b := ui.ButtonBase(c.Key("accent-"+name)).Size(24, 24).Radius(999).Background(color).
							Label(accentLabel(name)).Tooltip(accentLabel(name)).FocusRing(false)
						if s.Accent == name {
							b.Border(2, p.text)
						}
						if b.Clicked() {
							s.Accent = name
							a.changed()
						}
					}
				})
			})
			row(tr("settings.detail_size"), tr("settings.detail_size_desc"), func() {
				sizes := []int{12, 14, 16, 18, 20, 22}
				labels := []string{"12", "14", "16", "18", "20", "22"}
				chosen := strconv.Itoa(int(s.DetailSize))
				if ui.Select(c.Key("detail-size"), &chosen, labels).Label(tr("settings.detail_size")).Width(110).Changed() {
					if n, err := strconv.Atoi(chosen); err == nil {
						s.DetailSize = float32(n)
					}
					a.changed()
				}
				_ = sizes
			})
			row(tr("settings.layout"), tr("settings.layout_desc"), func() {
				labels := make([]string, len(layoutOptions))
				chosen := ""
				for i, v := range layoutOptions {
					labels[i] = layoutLabel(v)
					if v == s.Layout {
						chosen = labels[i]
					}
				}
				if chosen == "" {
					chosen = labels[0]
				}
				if ui.Select(c.Key("layout"), &chosen, labels).Label(tr("settings.layout")).Width(180).Changed() {
					for i, label := range labels {
						if label == chosen {
							a.setLayout(layoutOptions[i])
						}
					}
				}
			})
		})

		group(tr("settings.group.download"), func() {
			row(tr("settings.download_dir"),
				a.cfg.Download.Dir+"\n"+tr("settings.restart_hint"), func() {
					if ui.Button(c.Key("choose-download-dir"), tr("settings.download_dir_choose")).Clicked() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent:      a.settingsWin,
							Title:       tr("settings.download_dir_choose"),
							DefaultPath: a.cfg.Download.Dir,
							Directory:   true,
						})
						if err == nil && len(paths) > 0 {
							a.cfg.Download.Dir = paths[0]
							a.saveDownloadPrefs()
							a.changed()
						}
					}
				})
			row(tr("settings.rate_limit"), tr("settings.rate_limit_desc"), func() {
				values := []int{0, 100, 256, 512, 1024, 2048, 4096}
				labels := []string{tr("settings.rate_limit_unlimited")}
				for _, v := range values[1:] {
					labels = append(labels, fmt.Sprintf("%d KB/s", v))
				}
				chosen := labels[0]
				for i, v := range values {
					if v == a.cfg.Download.RateLimitKB {
						chosen = labels[i]
					}
				}
				if ui.Select(c.Key("rate-limit"), &chosen, labels).Label(tr("settings.rate_limit")).Width(150).Changed() {
					for i, label := range labels {
						if label == chosen {
							a.cfg.Download.RateLimitKB = values[i]
						}
					}
					a.saveDownloadPrefs()
					a.changed()
				}
			})
			row(tr("settings.enable_upload"), tr("settings.enable_upload_desc"), func() {
				if ui.Switch(c.Key("enable-upload"), &a.cfg.Network.EnableUpload).
					Label(tr("settings.enable_upload")).Changed() {
					a.saveDownloadPrefs()
					a.changed()
				}
			})
			row(tr("settings.save_torrent"), tr("settings.save_torrent_desc"), func() {
				on := a.cfg.SaveTorrentEnabled()
				if ui.Switch(c.Key("save-torrent"), &on).Label(tr("settings.save_torrent")).Changed() {
					a.cfg.Storage.SaveTorrent = &on
					a.saveDownloadPrefs()
					a.changed()
				}
			})
			row(tr("settings.clipboard_prompt"), tr("settings.clipboard_prompt_desc"), func() {
				if ui.Switch(c.Key("clipboard-prompt"), &s.WatchClipboard).Label(tr("settings.clipboard_prompt")).Changed() {
					a.changed()
				}
			})
			row(tr("settings.clipboard_background"), tr("settings.clipboard_background_desc"), func() {
				sw := ui.Switch(c.Key("clipboard-background"), &s.WatchClipboardBg).Label(tr("settings.clipboard_background"))
				sw.Disabled(!s.WatchClipboard).Opacity(opacity(s.WatchClipboard))
				if sw.Changed() {
					a.changed()
				}
			})
			row(tr("settings.auto_retry"), tr("settings.auto_retry_desc"), func() {
				values := []int{0, 15, 30, 60, 120, 360}
				labels := []string{
					tr("settings.retry_off"), tr("settings.retry_15"), tr("settings.retry_30"),
					tr("settings.retry_60"), tr("settings.retry_120"), tr("settings.retry_360"),
				}
				chosen := labels[2]
				for i, v := range values {
					if v == s.AutoRetryMin {
						chosen = labels[i]
					}
				}
				if ui.Select(c.Key("auto-retry"), &chosen, labels).Label(tr("settings.auto_retry_label")).Width(150).Changed() {
					for i, label := range labels {
						if label == chosen {
							s.AutoRetryMin = values[i]
						}
					}
					a.changed()
				}
			})
			row(tr("settings.notify_done"), tr("settings.notify_done_desc"), func() {
				sw := ui.Switch(c.Key("notify-done"), &s.NotifyDone).Label(tr("settings.notify_done"))
				if !notificationsSupported() {
					sw.Disabled(true).Opacity(0.45)
				}
				if sw.Changed() {
					a.changed()
				}
			})
			row(tr("settings.notify_error"), tr("settings.notify_error_desc"), func() {
				sw := ui.Switch(c.Key("notify-error"), &s.NotifyError).Label(tr("settings.notify_error"))
				if !notificationsSupported() {
					sw.Disabled(true).Opacity(0.45)
				}
				if sw.Changed() {
					a.changed()
				}
			})
			row(tr("settings.start_all"), tr("settings.start_all_desc"), func() {
				if ui.Button(c.Key("settings-start-all"), tr("common.start")).Clicked() {
					a.startAll()
				}
			})
		})

		group(tr("settings.group.network"), func() {
			// 网络开关共用一套「改配置 → 写 settings 表 → 刷新」逻辑，
			// 以后新增开关只要再加一行 netRow。
			netRow := func(label, desc string, value *bool, key string) {
				row(label, desc+"\n"+tr("settings.restart_hint"), func() {
					if ui.Switch(c.Key(key), value).Label(label).Changed() {
						a.saveDownloadPrefs()
						a.changed()
					}
				})
			}
			netRow(tr("settings.auto_trackers"), tr("settings.auto_trackers_desc"),
				&a.cfg.Network.AutoTrackers, "auto-trackers")
			netRow(tr("settings.enable_dht"), tr("settings.enable_dht_desc"),
				&a.cfg.Network.EnableDHT, "enable-dht")
			netRow(tr("settings.enable_pex"), tr("settings.enable_pex_desc"),
				&a.cfg.Network.EnablePEX, "enable-pex")
			netRow(tr("settings.port_mapping"), tr("settings.port_mapping_desc"),
				&a.cfg.Network.EnablePortMapping, "enable-port-mapping")
			row(tr("settings.magnet_timeout"),
				tr("settings.magnet_timeout_desc")+"\n"+tr("settings.restart_hint"), func() {
					values := []int{60, 120, 300, 600}
					labels := make([]string, len(values))
					chosen := labels[2]
					for i, v := range values {
						labels[i] = tr("settings.seconds", v)
						if v == a.cfg.Network.MagnetTimeoutSec {
							chosen = labels[i]
						}
					}
					if chosen == "" {
						chosen = labels[2]
					}
					if ui.Select(c.Key("magnet-timeout"), &chosen, labels).
						Label(tr("settings.magnet_timeout")).Width(140).Changed() {
						for i, label := range labels {
							if label == chosen {
								a.cfg.Network.MagnetTimeoutSec = values[i]
							}
						}
						a.saveDownloadPrefs()
						a.changed()
					}
				})
			row(tr("settings.extra_trackers"),
				tr("settings.extra_trackers_desc", len(a.cfg.Network.ExtraTrackers)), func() {
					ui.Row(c).Gap(6).Children(func() {
						if ui.Button(c.Key("import-trackers"), tr("settings.extra_trackers_import")).Clicked() {
							a.importTrackers()
						}
						if ui.Button(c.Key("clear-trackers"), tr("settings.extra_trackers_clear")).Clicked() {
							a.clearTrackers()
						}
					})
				})
			row(tr("settings.tracker_check"), tr("settings.tracker_check_desc"), func() {
				if ui.Button(c.Key("tracker-check"), tr("settings.tracker_check")).Clicked() {
					a.checkTrackers()
				}
			})
			row(tr("settings.boost_now"), tr("settings.boost_now_desc"), func() {
				if ui.Button(c.Key("boost-now"), tr("settings.boost_now")).Clicked() {
					a.boostSources()
				}
			})
			row(tr("settings.network_doctor"), tr("settings.network_doctor_desc"), func() {
				if ui.Button(c.Key("network-doctor"), tr("settings.network_doctor")).Clicked() {
					a.openNetworkDoctor()
				}
			})
		})

		group(tr("settings.group.tray"), func() {
			row(tr("settings.show_tray"), tr("settings.show_tray_desc"), func() {
				if ui.Switch(c.Key("show-tray"), &s.ShowTray).Label(tr("settings.show_tray")).Changed() {
					a.changed()
				}
			})
			row(tr("settings.close_to_tray"), tr("settings.close_to_tray_desc"), func() {
				sw := ui.Switch(c.Key("close-to-tray"), &s.CloseToTray).Label(tr("settings.close_to_tray"))
				sw.Disabled(!s.ShowTray).Opacity(opacity(s.ShowTray))
				if sw.Changed() {
					a.changed()
				}
			})
		})

		group(tr("settings.group.data"), func() {
			desc := ""
			if a.st != nil {
				desc = fmt.Sprintf("%s\n%s", a.st.Path(), formatBytes(a.st.Size()))
			}
			row(tr("settings.state_db"), desc, func() {
				if ui.Button(c.Key("vacuum"), tr("common.organize")).Clicked() {
					a.vacuum()
				}
			})
			row(tr("settings.magnet_list"), tr("settings.magnet_list_desc"), func() {
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key("settings-import"), tr("common.import")).Clicked() {
						a.importMagnets()
					}
					if ui.Button(c.Key("settings-export"), tr("common.export")).Clicked() {
						a.exportMagnets()
					}
				})
			})
			row(tr("settings.search_history"), tr("settings.search_history_desc"), func() {
				if ui.Button(c.Key("clear-searches"), tr("common.clear")).Clicked() {
					a.clearSearchHistory()
				}
			})
		})

		if a.updates {
			group(tr("settings.group.updates"), func() {
				if !a.canSelfUpdate {
					desc := tr("settings.update_unavailable_desc")
					if v := mygo.App.Version(); v != "" {
						desc = tr("settings.current_version", v) + desc
					}
					row(tr("settings.update_unavailable"), desc, func() {
						if ui.Button(c.Key("open-releases"), tr("settings.open_releases")).Clicked() {
							a.openReleases()
						}
					})
					return
				}
				desc := tr("settings.update_check_desc")
				if t := lastUpdateCheck(); !t.IsZero() {
					desc += tr("settings.last_check", relativeTime(t))
				}
				row(tr("settings.auto_check"), desc, func() {
					on := updateChecks()
					if ui.Switch(c.Key("update-checks"), &on).Label(tr("settings.auto_check")).Changed() {
						setUpdateChecks(on)
					}
				})
				row(tr("settings.auto_download"), tr("settings.auto_download_desc"), func() {
					on := updateDownloads()
					if ui.Switch(c.Key("update-downloads"), &on).Label(tr("settings.auto_download")).Disabled(!updateChecks()).Changed() {
						setUpdateDownloads(on)
					}
				})
				row(tr("settings.check_updates"), tr("settings.check_updates_desc", mygo.App.Version()), func() {
					if ui.Button(c.Key("check-updates"), tr("settings.check_updates")).Clicked() {
						a.checkUpdates()
					}
				})
			})
		}

		group(tr("settings.group.about"), func() {
			row(tr("app.name"), tr("app.tagline"), func() {
				ui.Text(c, tr("settings.version", mygo.App.Version())).FontSize(12).TextColor(p.faint)
			})
		})
	})
}

func opacity(on bool) float32 {
	if on {
		return 1
	}
	return 0.45
}

func formatBytes(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1<<10:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
}
