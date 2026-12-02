package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"mago/internal/netboost"
)

func TestDefaultConfigPaths(t *testing.T) {
	base := filepath.Join(t.TempDir(), "runtimes")
	cfg := Default(base)
	if cfg.Download.Dir != filepath.Join(base, "downloads") || cfg.Download.RateLimitKB != 0 {
		t.Fatalf("download 默认值错误: %+v", cfg.Download)
	}
	if cfg.Network.ListenPort != 42069 || !cfg.Network.EnableUpload ||
		cfg.Network.MaxPeers != 50 || cfg.Network.MagnetTimeoutSec != 300 {
		t.Fatalf("network 默认值错误: %+v", cfg.Network)
	}
	if !cfg.Network.EnableDHT || !cfg.Network.EnablePEX ||
		!cfg.Network.EnablePortMapping || !cfg.Network.AutoTrackers {
		t.Fatalf("找 peer 的四条路径应默认全开: %+v", cfg.Network)
	}
	if len(cfg.AllTrackers()) == 0 {
		t.Fatal("默认应带内置公共 tracker 清单")
	}
	if cfg.Storage.StateDB != filepath.Join(base, "state", "state.db") ||
		cfg.Storage.CompletionDir != filepath.Join(base, "completion") ||
		cfg.Storage.TorrentDir != filepath.Join(base, "torrents") {
		t.Fatalf("storage 默认值错误: %+v", cfg.Storage)
	}
	if cfg.Storage.StateDB != StateDB(base) {
		t.Fatal("状态库路径应与 StateDB 一致")
	}
	if !cfg.SaveTorrentEnabled() {
		t.Fatal("默认应导出 .torrent 文件")
	}
}

func TestFromSettingsOverridesDefaults(t *testing.T) {
	base := t.TempDir()
	cfg := FromSettings(map[string]string{
		KeyDownloadDir:   filepath.Join(base, "my-downloads"),
		KeyRateLimitKB:   "512",
		KeyListenPort:    "6881",
		KeyEnableUpload:  "false",
		KeyMaxPeers:      "120",
		KeyMagnetTimeout: "600",
		KeySaveTorrent:   "false",
		KeyTorrentDir:    "./seeds",
		KeyEnableDHT:     "false",
		KeyAutoTrackers:  "false",
		KeyExtraTrackers: "udp://mine.example:6969/announce\nhttps://mine.example/announce",
	}, base)
	if cfg.Download.Dir != filepath.Join(base, "my-downloads") || cfg.Download.RateLimitKB != 512 {
		t.Fatalf("下载设置未覆盖: %+v", cfg.Download)
	}
	if cfg.Network.ListenPort != 6881 || cfg.Network.EnableUpload ||
		cfg.Network.MaxPeers != 120 || cfg.Network.MagnetTimeoutSec != 600 {
		t.Fatalf("网络设置未覆盖: %+v", cfg.Network)
	}
	if cfg.Network.EnableDHT || cfg.Network.AutoTrackers || len(cfg.Network.ExtraTrackers) != 2 {
		t.Fatalf("新增网络项未覆盖: %+v", cfg.Network)
	}
	if len(cfg.AllTrackers()) != 2 {
		t.Fatalf("关闭自动补充后只应用自定义清单，得到 %+v", cfg.AllTrackers())
	}
	if cfg.SaveTorrentEnabled() {
		t.Fatal("saveTorrent=false 未生效")
	}
	if cfg.Storage.TorrentDir != filepath.Join(base, "seeds") {
		t.Fatalf("种子目录未覆盖: %s", cfg.Storage.TorrentDir)
	}
}

func TestFromSettingsRejectsInvalidValues(t *testing.T) {
	base := t.TempDir()
	cfg := FromSettings(map[string]string{
		KeyDownloadDir:   "   ",
		KeyRateLimitKB:   "-1",
		KeyListenPort:    "70000",
		KeyEnableUpload:  "maybe",
		KeyMaxPeers:      "0",
		KeyMagnetTimeout: "abc",
		KeySaveTorrent:   "nope",
		KeyTorrentDir:    "",
	}, base)
	def := Default(base)
	if cfg.Download != def.Download || !reflect.DeepEqual(cfg.Network, def.Network) {
		t.Fatalf("非法值应回退默认: got=%+v/%+v want=%+v/%+v",
			cfg.Download, cfg.Network, def.Download, def.Network)
	}
	if cfg.Storage.TorrentDir != def.Storage.TorrentDir || !cfg.SaveTorrentEnabled() {
		t.Fatal("存储项也应回退默认")
	}
}

func TestToSettingsRoundTrip(t *testing.T) {
	base := t.TempDir()
	cfg := Default(base)
	cfg.Download.Dir = filepath.Join(base, "custom")
	cfg.Download.RateLimitKB = 256
	cfg.Network.EnableUpload = false
	cfg.Network.EnablePEX = false
	cfg.Network.ExtraTrackers = []string{"https://mine.example/announce"}
	off := false
	cfg.Storage.SaveTorrent = &off

	got := FromSettings(cfg.ToSettings(), base)
	if got.Download != cfg.Download || !reflect.DeepEqual(got.Network, cfg.Network) {
		t.Fatalf("往返后配置不一致: got=%+v/%+v want=%+v/%+v",
			got.Download, got.Network, cfg.Download, cfg.Network)
	}
	if got.Storage.TorrentDir != cfg.Storage.TorrentDir ||
		got.SaveTorrentEnabled() != cfg.SaveTorrentEnabled() {
		t.Fatalf("往返后存储项不一致: %+v", got.Storage)
	}
}

func TestBaseDirFromRuntimeTree(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "runtimes")
	if err := os.MkdirAll(filepath.Join(base, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(base, "bin", "mago.exe")
	if got := baseDirFrom(exe); got != base {
		t.Fatalf("runtimes 树应定位到 %s，得到 %s", base, got)
	}
}

func TestBaseDirFromMyGoDevTree(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "runtimes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mygo.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, ".mygo", "dev", "windows-amd64", "mago Dev.exe")
	want := filepath.Join(root, "runtimes", "dev")
	if got := baseDirFrom(exe); got != want {
		t.Fatalf("mygo dev 应使用独立的 %s，得到 %s", want, got)
	}
}

func TestBaseDirFromStandaloneExe(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "mago.exe")
	if got := baseDirFrom(exe); got != dir {
		t.Fatalf("找不到便携树时应退化为可执行文件同级 %s，得到 %s", dir, got)
	}
}

func TestBaseDirHonorsEnvironment(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MAGO_RUNTIMES", root)
	got, err := BaseDir()
	if err != nil || got != root {
		t.Fatalf("MAGO_RUNTIMES 应覆盖路径解析: %s, %v", got, err)
	}
}

func TestBaseDirUsesDevSubdirectory(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "runtimes")
	if err := os.MkdirAll(filepath.Join(base, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mygo.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(base, "bin", "mago.exe")
	if got := baseDirFrom(exe); got != base {
		t.Fatalf("非 dev 模式应定位到 %s，得到 %s", base, got)
	}
	t.Setenv("MYGO_DEV", "1")
	want := filepath.Join(base, "dev")
	if got := baseDirFrom(exe); got != want {
		t.Fatalf("dev 模式应定位到 %s，得到 %s", want, got)
	}
}

func TestBaseDirDetectsDevExecutablePath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "runtimes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mygo.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, ".mygo", "dev", "windows-amd64", "mago.exe")
	want := filepath.Join(root, "runtimes", "dev")
	if got := baseDirFrom(exe); got != want {
		t.Fatalf("mygo dev 二进制应定位到 %s，得到 %s", want, got)
	}
}

func TestDevModeFromEnvironment(t *testing.T) {
	t.Setenv("MYGO_DEV", "1")
	if !DevMode() {
		t.Fatal("MYGO_DEV=1 应识别为开发模式")
	}
}

// TestResolveLocationsUsesUserDirsForInstalledExe 覆盖 Linux 安装包报
// permission denied 的场景：可执行文件在只读的 /opt 下，数据必须落到用户目录。
func TestResolveLocationsUsesUserDirsForInstalledExe(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "opt", "mago", "mago")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	// 隔离真实用户目录，测试不污染本机配置。
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", filepath.Join(root, "appdata"))
		t.Setenv("LOCALAPPDATA", filepath.Join(root, "localappdata"))
		t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	case "darwin":
		t.Setenv("HOME", filepath.Join(root, "home"))
	default:
		t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg-data"))
		t.Setenv("HOME", filepath.Join(root, "home"))
	}
	dataDir, err := resolveLocationsFrom(exe, "")
	if err != nil {
		t.Fatalf("解析安装路径失败: %v", err)
	}
	installDir := filepath.Dir(exe)
	if strings.HasPrefix(dataDir, installDir) {
		t.Fatalf("只读安装目录不应被写入: data=%s", dataDir)
	}
	if filepath.Base(dataDir) != "mago" {
		t.Fatalf("数据应落在 mago 用户目录: %s", dataDir)
	}
}

func TestAllTrackersMergesBuiltinsAndCustom(t *testing.T) {
	base := t.TempDir()
	custom := "udp://mine.example:6969/announce\nhttp://tracker.opentrackr.org:1337/announce/"
	cfg := FromSettings(map[string]string{KeyExtraTrackers: custom}, base)
	got := cfg.AllTrackers()
	if len(got) != len(netboost.DefaultTrackers)+1 {
		t.Fatalf("内置清单 + 1 个自定义（另一个与内置重复）应为 %d 项，得到 %+v",
			len(netboost.DefaultTrackers)+1, got)
	}
	if got[0] != netboost.DefaultTrackers[0] {
		t.Fatal("内置清单应排在前面")
	}
	if got[len(got)-1] != "udp://mine.example:6969/announce" {
		t.Fatalf("自定义清单应排在后面: %s", got[len(got)-1])
	}
}

func TestDisabledTrackersRoundTripAndFilter(t *testing.T) {
	base := t.TempDir()
	cfg := Default(base)
	builtin := netboost.DefaultTrackers[0]
	// 尾斜杠应与内置项归一化后命中，验证排除表不依赖精确字符串。
	cfg.Network.DisabledTrackers = []string{builtin + "/"}
	cfg.Network.ExtraTrackers = []string{"https://mine.example/announce", "udp://keep.example:80/announce"}

	got := FromSettings(cfg.ToSettings(), base)
	if !reflect.DeepEqual(got.Network.DisabledTrackers, cfg.Network.DisabledTrackers) {
		t.Fatalf("排除表往返丢失: %+v", got.Network.DisabledTrackers)
	}
	list := got.AllTrackers()
	want := len(netboost.DefaultTrackers) - 1 + 2 // 停用 1 个内置，追加 2 个自定义
	if len(list) != want {
		t.Fatalf("停用项应被过滤，期望 %d 项，得到 %d: %+v", want, len(list), list)
	}
	for _, item := range list {
		if item == builtin {
			t.Fatalf("停用的内置项仍出现在清单里: %s", item)
		}
	}
	got.Network.AutoTrackers = false
	if len(got.AllTrackers()) != 2 {
		t.Fatal("关闭自动补充时排除表不应误删自定义项")
	}
}

func TestResolveLocationsPrefersPortableTree(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "runtimes", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "runtimes", "bin", "mago")
	dataDir, err := resolveLocationsFrom(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	if dataDir != filepath.Join(root, "runtimes") {
		t.Fatalf("便携模式的数据目录错误: %s", dataDir)
	}
	alt := filepath.Join(root, "alt")
	dataDir, err = resolveLocationsFrom(exe, alt)
	if err != nil {
		t.Fatal(err)
	}
	if dataDir != alt {
		t.Fatalf("MAGO_RUNTIMES 应优先: %s", dataDir)
	}
}
