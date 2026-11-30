// Package config 负责加载、校验并生成 magdown 的 TOML 配置文件。
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// ErrCreated 表示首次运行时已写出默认配置文件；此时应提示用户修改后重新运行。
var ErrCreated = errors.New("默认配置文件已生成")

const defaultConfigTemplate = `# 磁力下载客户端配置（magdown）
# 修改后需重启程序生效；限速无法在运行中动态调整。
# 相对路径均相对于 runtimes 目录（可执行文件位于 runtimes/bin 时）。

[download]
# 文件保存目录
dir = "./downloads"
# 下载限速（KB/s），0 表示不限速
rate_limit_kb = 0

[network]
# BT 监听端口，0 表示随机
listen_port = 42069
# 是否启用上传（建议保持 true，有助于获取 peer）
enable_upload = true
# 最大连接 peer 数（对每个 torrent 生效）
max_peers = 50
# 等待磁力元数据的最长秒数，超时则放弃该任务
magnet_timeout_sec = 120

[storage]
# 状态数据库路径（纯 Go SQLite）
state_db = "./state/state.db"
# piece 完成度持久化目录（断点续传关键，使用 BoltDB 后端，无 CGO）
completion_dir = "./completion"
# 元数据获取成功后是否导出 .torrent 种子文件
save_torrent = true
# 种子文件保存目录
torrent_dir = "./torrents"
`

// Config 保存所有用户可调参数；代码中不硬编码这些值。
type Config struct {
	Download DownloadConfig `toml:"download"`
	Network  NetworkConfig  `toml:"network"`
	Storage  StorageConfig  `toml:"storage"`
}

type DownloadConfig struct {
	Dir         string `toml:"dir"`
	RateLimitKB int    `toml:"rate_limit_kb"`
}

type NetworkConfig struct {
	ListenPort       int  `toml:"listen_port"`
	EnableUpload     bool `toml:"enable_upload"`
	MaxPeers         int  `toml:"max_peers"`
	MagnetTimeoutSec int  `toml:"magnet_timeout_sec"`
}

type StorageConfig struct {
	StateDB       string `toml:"state_db"`
	CompletionDir string `toml:"completion_dir"`
	// 使用指针以区分“显式关闭”和旧配置缺少该键（缺少时按开启处理）。
	SaveTorrent *bool  `toml:"save_torrent"`
	TorrentDir  string `toml:"torrent_dir"`
}

// SaveTorrentEnabled 返回是否导出 .torrent 文件；未配置时默认开启。
func (c *Config) SaveTorrentEnabled() bool {
	return c.Storage.SaveTorrent == nil || *c.Storage.SaveTorrent
}

// BaseDir 返回运行时根目录：若可执行文件位于 runtimes 目录树内，则返回该
// runtimes 目录；否则退化为可执行文件所在目录，保持独立部署时的行为。
func BaseDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位可执行文件失败: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("解析可执行文件路径失败: %w", err)
	}
	for dir := filepath.Dir(exe); ; dir = filepath.Dir(dir) {
		if strings.EqualFold(filepath.Base(dir), "runtimes") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return filepath.Dir(exe), nil
}

// Path 返回配置文件路径：放在 runtimes/config/config.toml（若存在 runtimes 目录），
// 否则放在可执行文件同级。
func Path() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Base(base), "runtimes") {
		return filepath.Join(base, "config", "config.toml"), nil
	}
	return filepath.Join(base, "config.toml"), nil
}

// Load 读取配置；文件不存在时生成默认模板并返回 ErrCreated。
// 配置项拼写错误会导致解析失败，不静默使用零值配置。
func Load(path string) (*Config, error) {
	base, err := BaseDir()
	if err != nil {
		return nil, err
	}
	return load(path, base)
}

// load 是带显式运行时根目录的加载实现，便于测试。
func load(path, base string) (*Config, error) {
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("检查配置文件 %s 失败: %w", path, err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("创建配置目录 %s 失败: %w", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(defaultConfigTemplate), 0o644); err != nil {
			return nil, fmt.Errorf("生成默认配置 %s 失败: %w", path, err)
		}
		return nil, ErrCreated
	}

	var cfg Config
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return nil, fmt.Errorf("解析配置文件 %s 失败: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, key := range undecoded {
			keys = append(keys, key.String())
		}
		return nil, fmt.Errorf("配置文件 %s 存在无法识别的键（请检查拼写）: %s", path, strings.Join(keys, ", "))
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("配置文件 %s 校验失败: %w", path, err)
	}
	cfg.resolvePaths(base)
	return &cfg, nil
}

// resolvePaths 把相对路径解析为基于运行时根目录的绝对路径，
// 保证下载内容、数据库和完成度记录都落在 runtimes 下。
func (c *Config) resolvePaths(base string) {
	c.Download.Dir = resolvePath(base, c.Download.Dir)
	c.Storage.StateDB = resolvePath(base, c.Storage.StateDB)
	c.Storage.CompletionDir = resolvePath(base, c.Storage.CompletionDir)
	if strings.TrimSpace(c.Storage.TorrentDir) == "" {
		c.Storage.TorrentDir = "./torrents"
	}
	c.Storage.TorrentDir = resolvePath(base, c.Storage.TorrentDir)
}

func resolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

func (c *Config) validate() error {
	if strings.TrimSpace(c.Download.Dir) == "" {
		return errors.New("download.dir 不能为空")
	}
	if c.Download.RateLimitKB < 0 {
		return errors.New("download.rate_limit_kb 不能为负数")
	}
	if c.Network.ListenPort < 0 || c.Network.ListenPort > 65535 {
		return errors.New("network.listen_port 必须在 0..65535 之间")
	}
	if c.Network.MaxPeers <= 0 {
		return errors.New("network.max_peers 必须大于 0")
	}
	if c.Network.MagnetTimeoutSec <= 0 {
		return errors.New("network.magnet_timeout_sec 必须大于 0")
	}
	if strings.TrimSpace(c.Storage.StateDB) == "" {
		return errors.New("storage.state_db 不能为空")
	}
	if strings.TrimSpace(c.Storage.CompletionDir) == "" {
		return errors.New("storage.completion_dir 不能为空")
	}
	return nil
}
