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
	legacy := strings.Replace(defaultConfigTemplate, "save_torrent = true\n", "", 1)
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
	off := strings.Replace(defaultConfigTemplate, "save_torrent = true", "save_torrent = false", 1)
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
	typo := strings.Replace(defaultConfigTemplate, "rate_limit_kb = 0", "rate_limit_kbs = 0", 1)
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
	bad := strings.Replace(defaultConfigTemplate, "max_peers = 50", "max_peers = 0", 1)
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := load(path, base)
	if err == nil || !strings.Contains(err.Error(), "max_peers") {
		t.Fatalf("非法 max_peers 应导致校验失败，得到 %v", err)
	}
}
