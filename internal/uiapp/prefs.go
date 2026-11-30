package uiapp

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mago/internal/store"
)

// settings 保存桌面端的用户选择，和下载任务一起放在同一个 SQLite 文件中。
type settings struct {
	Appearance  string
	Accent      string
	Layout      string
	DetailSize  float32
	ShowTray    bool
	CloseToTray bool
	NotifyDone  bool
	NotifyError bool
	// WatchClipboard 是剪贴板提示的总开关：窗口回到前台时检查一次剪贴板。
	WatchClipboard bool
	// WatchClipboardBg 打开后改为后台持续轮询（每秒一次），
	// 隐藏到托盘也能提示；默认关闭，避免常驻读取剪贴板。
	WatchClipboardBg bool
	AutoRetryMin     int
	LastScope        string
	Language         string // 空表示跟随系统 / MAGO_LANG
	lastActivity     int64
}

const (
	layoutAll    = "all"
	layoutSplit  = "split"
	layoutDetail = "detail"
)

func defaultSettings() settings {
	return settings{
		Appearance:       "system",
		Accent:           "blue",
		Layout:           layoutAll,
		DetailSize:       15,
		ShowTray:         true,
		CloseToTray:      true,
		NotifyDone:       true,
		NotifyError:      true,
		WatchClipboard:   true,
		WatchClipboardBg: false,
		AutoRetryMin:     30,
		LastScope:        scopeAll,
	}
}

func loadSettings(st *store.Store) settings {
	out := defaultSettings()
	all, err := st.Settings()
	if err != nil {
		return out
	}
	if v := all["appearance"]; v == "system" || v == "light" || v == "dark" {
		out.Appearance = v
	}
	if v := all["accent"]; v != "" {
		if _, ok := accentColor(v, true); ok {
			out.Accent = v
		}
	}
	switch v := all["layout"]; v {
	case layoutAll, layoutSplit, layoutDetail:
		out.Layout = v
	}
	if v, err := strconv.Atoi(all["detailSize"]); err == nil && v >= 12 && v <= 24 {
		out.DetailSize = float32(v)
	}
	if v, ok := parseBool(all["showTray"]); ok {
		out.ShowTray = v
	}
	if v, ok := parseBool(all["closeToTray"]); ok {
		out.CloseToTray = v
	}
	if v, ok := parseBool(all["notifyDone"]); ok {
		out.NotifyDone = v
	}
	if v, ok := parseBool(all["notifyError"]); ok {
		out.NotifyError = v
	}
	if v, ok := parseBool(all["watchClipboard"]); ok {
		out.WatchClipboard = v
	}
	if v, ok := parseBool(all["watchClipboardBackground"]); ok {
		out.WatchClipboardBg = v
	}
	if v, err := strconv.Atoi(all["autoRetryMin"]); err == nil && v >= 0 {
		out.AutoRetryMin = v
	}
	if v := all["lastScope"]; v != "" {
		out.LastScope = v
	}
	if v := strings.TrimSpace(all["language"]); v != "" {
		out.Language = v
	}
	if v, err := strconv.ParseInt(all["lastActivity"], 10, 64); err == nil {
		out.lastActivity = v
	}
	out.ApplyAppearance()
	return out
}

func saveSettings(st *store.Store, v settings) error {
	pairs := [][2]string{
		{"appearance", v.Appearance},
		{"accent", v.Accent},
		{"layout", v.Layout},
		{"detailSize", strconv.Itoa(int(v.DetailSize))},
		{"showTray", strconv.FormatBool(v.ShowTray)},
		{"closeToTray", strconv.FormatBool(v.CloseToTray)},
		{"notifyDone", strconv.FormatBool(v.NotifyDone)},
		{"notifyError", strconv.FormatBool(v.NotifyError)},
		{"watchClipboard", strconv.FormatBool(v.WatchClipboard)},
		{"watchClipboardBackground", strconv.FormatBool(v.WatchClipboardBg)},
		{"autoRetryMin", strconv.Itoa(v.AutoRetryMin)},
		{"lastScope", v.LastScope},
		{"language", v.Language},
		{"lastActivity", strconv.FormatInt(v.lastActivity, 10)},
	}
	for _, p := range pairs {
		if err := st.SetSetting(p[0], p[1]); err != nil {
			return err
		}
	}
	return nil
}

func parseBool(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	}
	return false, false
}

// ApplyAppearance 让应用跟随系统或固定使用浅色 / 深色主题。
func (s settings) ApplyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func accentColor(name string, dark bool) (ui.Color, bool) {
	hue, ok := map[string]float32{"red": 25, "orange": 65, "green": 150, "blue": 250, "purple": 300}[name]
	if !ok {
		return ui.Color{}, false
	}
	l := float32(0.60)
	if dark {
		l = 0.72
	}
	return ui.Oklch(l, 0.19, hue), true
}

var accentNames = []string{"red", "orange", "green", "blue", "purple"}

// accentLabel 返回强调色的本地化名称。
func accentLabel(name string) string {
	switch name {
	case "red":
		return tr("accent.red")
	case "orange":
		return tr("accent.orange")
	case "green":
		return tr("accent.green")
	case "blue":
		return tr("accent.blue")
	case "purple":
		return tr("accent.purple")
	default:
		return name
	}
}
