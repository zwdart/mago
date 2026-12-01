package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadUsesBuiltinDefaultsWhenMissing(t *testing.T) {
	base := filepath.Join(t.TempDir(), "runtimes")
	path := filepath.Join(base, "config", "config.toml")
	cfg, err := load(path, base)
	if err != nil {
		t.Fatalf("缺少配置文件时应使用内置默认值: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load 不应写入配置文件，得到 %v", err)
	}
	if cfg.Download.Dir != filepath.Join(base, "downloads") || cfg.Download.RateLimitKB != 0 {
		t.Fatalf("download 配置解析错误: %+v", cfg.Download)
	}
	if cfg.Network.ListenPort != 42069 || !cfg.Network.EnableUpload || cfg.Network.MaxPeers != 50 {
		t.Fatalf("network 配置解析错误: %+v", cfg.Network)
	}
	if cfg.Storage.StateDB != filepath.Join(base, "state", "state.db") ||
		cfg.Storage.CompletionDir != filepath.Join(base, "completion") ||
		cfg.Storage.TorrentDir != filepath.Join(base, "torrents") {
		t.Fatalf("storage 配置解析错误: %+v", cfg.Storage)
	}
	if !cfg.SaveTorrentEnabled() {
		t.Fatal("默认应导出 .torrent 文件")
	}
}

func TestLoadLegacyConfigDefaultsTorrentExport(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config.toml")
	legacy := strings.Replace(defaultConfigTemplate(), "save_torrent = true\n", "", 1)
	legacy = strings.Replace(legacy, "torrent_dir = \"./torrents\"\n", "", 1)
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, base)
	if err != nil {
		t.Fatalf("旧配置应仍可加载: %v", err)
	}
	if !cfg.SaveTorrentEnabled() || cfg.Storage.TorrentDir != filepath.Join(base, "torrents") {
		t.Fatalf("旧配置的种子导出默认值错误: %+v", cfg.Storage)
	}
}

func TestLoadHonorsDisabledTorrentExport(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config.toml")
	off := strings.Replace(defaultConfigTemplate(), "save_torrent = true", "save_torrent = false", 1)
	if err := os.WriteFile(path, []byte(off), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, base)
	if err != nil {
		t.Fatalf("显式关闭导出应可加载: %v", err)
	}
	if cfg.SaveTorrentEnabled() {
		t.Fatal("save_torrent = false 应关闭导出")
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config.toml")
	typo := strings.Replace(defaultConfigTemplate(), "rate_limit_kb = 0", "rate_limit_kbs = 0", 1)
	if err := os.WriteFile(path, []byte(typo), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := load(path, base)
	if err == nil || !strings.Contains(err.Error(), "rate_limit_kbs") {
		t.Fatalf("拼写错误的键应导致解析失败，得到 %v", err)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config.toml")
	bad := strings.Replace(defaultConfigTemplate(), "max_peers = 50", "max_peers = 0", 1)
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := load(path, base)
	if err == nil || !strings.Contains(err.Error(), "max_peers") {
		t.Fatalf("非法 max_peers 应导致校验失败，得到 %v", err)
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
		t.Fatalf("独立部署应定位到可执行文件同级 %s，得到 %s", dir, got)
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

func TestInitWritesTemplateAndKeepsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.toml")
	if err := Init(path); !errors.Is(err, ErrCreated) {
		t.Fatalf("Init 应返回 ErrCreated，得到 %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("模板未生成: %v", err)
	}
	if err := os.WriteFile(path, []byte("# hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Init(path); err == nil || errors.Is(err, ErrCreated) {
		t.Fatalf("已存在的配置不应被覆盖，得到 %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hand written") {
		t.Fatal("Init 覆盖了已有配置内容")
	}
}

func TestGeneratedTemplateMatchesBuiltinDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := Init(path); !errors.Is(err, ErrCreated) {
		t.Fatalf("Init 失败: %v", err)
	}
	fromFile, err := load(path, dir)
	if err != nil {
		t.Fatalf("解析生成的模板失败: %v", err)
	}
	builtin, err := defaults(dir)
	if err != nil {
		t.Fatalf("内置默认值失败: %v", err)
	}
	if fromFile.Download != builtin.Download || fromFile.Network != builtin.Network {
		t.Fatalf("模板与内置默认值不一致: file=%+v builtin=%+v", fromFile, builtin)
	}
	if fromFile.Storage.StateDB != builtin.Storage.StateDB ||
		fromFile.Storage.CompletionDir != builtin.Storage.CompletionDir ||
		fromFile.Storage.TorrentDir != builtin.Storage.TorrentDir ||
		fromFile.SaveTorrentEnabled() != builtin.SaveTorrentEnabled() {
		t.Fatalf("存储默认值不一致: file=%+v builtin=%+v", fromFile.Storage, builtin.Storage)
	}
}

// TestResolveLocationsUsesUserDirsForInstalledExe 覆盖 Linux 安装包报
// permission denied 的场景：可执行文件在只读的 /opt 下，不能往同级写文件。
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
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg-config"))
		t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg-data"))
		t.Setenv("HOME", filepath.Join(root, "home"))
	}
	cfgPath, dataDir, err := resolveLocationsFrom(exe, "")
	if err != nil {
		t.Fatalf("解析安装路径失败: %v", err)
	}
	installDir := filepath.Dir(exe)
	if strings.HasPrefix(cfgPath, installDir) || strings.HasPrefix(dataDir, installDir) {
		t.Fatalf("只读安装目录不应被写入: config=%s data=%s", cfgPath, dataDir)
	}
	if filepath.Base(filepath.Dir(cfgPath)) != "mago" || filepath.Base(dataDir) != "mago" {
		t.Fatalf("配置与数据应落在 mago 用户目录: config=%s data=%s", cfgPath, dataDir)
	}
}

func TestResolveLocationsPrefersPortableTree(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "runtimes", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "runtimes", "bin", "mago")
	cfgPath, dataDir, err := resolveLocationsFrom(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfgPath != filepath.Join(root, "runtimes", "config", "config.toml") {
		t.Fatalf("便携模式的配置路径错误: %s", cfgPath)
	}
	if dataDir != filepath.Join(root, "runtimes") {
		t.Fatalf("便携模式的数据目录错误: %s", dataDir)
	}
	alt := filepath.Join(root, "alt")
	cfgPath, dataDir, err = resolveLocationsFrom(exe, alt)
	if err != nil {
		t.Fatal(err)
	}
	if cfgPath != filepath.Join(alt, "config.toml") || dataDir != alt {
		t.Fatalf("MAGO_RUNTIMES 应优先: config=%s data=%s", cfgPath, dataDir)
	}
}
