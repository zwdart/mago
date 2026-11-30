package uiapp

import (
	"path/filepath"
	"testing"

	"mago/internal/store"
)

// 默认策略：只在窗口回到前台时检查剪贴板，不常驻后台读取。
func TestClipboardDefaults(t *testing.T) {
	d := defaultSettings()
	if !d.WatchClipboard {
		t.Fatal("剪贴板提示总开关应默认开启")
	}
	if d.WatchClipboardBg {
		t.Fatal("后台持续监听应默认关闭")
	}
}

func TestParseBoolFalse(t *testing.T) {
	if v, ok := parseBool("false"); !ok || v {
		t.Fatal("parseBool 必须把 false 识别为有效的关闭值")
	}
	if v, ok := parseBool("true"); !ok || !v {
		t.Fatal("parseBool 必须把 true 识别为有效的开启值")
	}
}

// 两个开关都要能持久化，且关闭状态重启后不会被默认值覆盖。
func TestClipboardPrefsPersist(t *testing.T) {
	db := filepath.Join(t.TempDir(), "state", "state.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	s := defaultSettings()
	s.WatchClipboard = false
	s.WatchClipboardBg = true
	if err := saveSettings(st, s); err != nil {
		t.Fatal(err)
	}
	all, err := st.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if all["watchClipboard"] != "false" || all["watchClipboardBackground"] != "true" {
		t.Fatalf("剪贴板设置未正确写入: %+v", all)
	}
	if v, ok := parseBool(all["watchClipboard"]); !ok || v {
		t.Fatal("总开关的关闭状态无法读回")
	}
	if v, ok := parseBool(all["watchClipboardBackground"]); !ok || !v {
		t.Fatal("后台监听的开启状态无法读回")
	}
}

// 新的默认布局是「左侧 + 中间」，且旧版 layout 键不能把它覆盖成三栏。
func TestLayoutDefaults(t *testing.T) {
	if defaultSettings().Layout != layoutSideList {
		t.Fatalf("默认布局应为左侧 + 中间，实际为 %q", defaultSettings().Layout)
	}
}

func TestLayoutModePersist(t *testing.T) {
	db := filepath.Join(t.TempDir(), "state", "state.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SetSetting("layout", layoutAll); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(st).Layout; got != layoutSideList {
		t.Fatalf("旧 layout 键不应覆盖新默认布局，实际为 %q", got)
	}

	s := defaultSettings()
	s.Layout = layoutListOnly
	if err := saveSettings(st, s); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(st).Layout; got != layoutListOnly {
		t.Fatalf("布局偏好未能持久化读回，实际为 %q", got)
	}
}
