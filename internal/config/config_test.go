package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadGeneratesDefaultAndParses(t *testing.T) {
	base := filepath.Join(t.TempDir(), "runtimes")
	path := filepath.Join(base, "config", "config.toml")
	if _, err := load(path, base); !errors.Is(err, ErrCreated) {
		t.Fatalf("首次加载应返回 ErrCreated，得到 %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("默认配置文件未生成: %v", err)
	}

	cfg, err := load(path, base)
	if err != nil {
		t.Fatalf("解析默认配置失败: %v", err)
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
