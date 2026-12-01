// Package config 负责加载、校验并生成 magdown 的 TOML 配置文件。
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"

	"mago/internal/i18n"
)

// ErrCreated 表示 Init 已写出默认配置模板，调用方可据此打印提示。
var ErrCreated = i18n.Error("err.config_created")

// defaultConfigTemplate 按当前语言生成带注释的默认配置模板。
func defaultConfigTemplate() string {
	return strings.Join([]string{
		i18n.T("config.comment.header"),
		i18n.T("config.comment.restart"),
		i18n.T("config.comment.relative"),
		"",
		"[download]",
		i18n.T("config.comment.download_dir"),
		`dir = "./downloads"`,
		i18n.T("config.comment.rate_limit"),
		"rate_limit_kb = 0",
		"",
		"[network]",
		i18n.T("config.comment.listen_port"),
		"listen_port = 42069",
		i18n.T("config.comment.enable_upload"),
		"enable_upload = true",
		i18n.T("config.comment.max_peers"),
		"max_peers = 50",
		i18n.T("config.comment.magnet_timeout"),
		"magnet_timeout_sec = 120",
		"",
		"[storage]",
		i18n.T("config.comment.state_db"),
		`state_db = "./state/state.db"`,
		i18n.T("config.comment.completion_dir"),
		`completion_dir = "./completion"`,
		i18n.T("config.comment.save_torrent"),
		"save_torrent = true",
		i18n.T("config.comment.torrent_dir"),
		`torrent_dir = "./torrents"`,
		"",
	}, "\n")
}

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

// resolveLocations 决定配置文件位置与运行时数据根目录。优先级如下：
//
//  1. MAGO_RUNTIMES：便携模式 / CI，配置与数据都放在指定目录；
//  2. 可执行文件位于含 runtimes/ 或 mygo.json 的目录树：源码 / 开发模式，
//     沿用项目自带的 runtimes 目录；
//  3. 系统安装（/opt、/usr/bin 等只读位置）：配置放用户配置目录，
//     下载内容、状态库和完成度放用户数据目录，遵循 XDG 规范。
//
// 第 3 条是 Linux 安装包的关键：/opt/mago 属于 root，普通用户无权写，
// 把文件写到可执行文件同级必然报 permission denied。
func resolveLocations() (configPath, dataDir string, err error) {
	exe, err := os.Executable()
	if err != nil {
		return "", "", i18n.Errorf("err.locate_exe", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return resolveLocationsFrom(exe, os.Getenv("MAGO_RUNTIMES"))
}

func resolveLocationsFrom(exe, envRuntimes string) (configPath, dataDir string, err error) {
	if v := strings.TrimSpace(envRuntimes); v != "" {
		base, err := filepath.Abs(v)
		if err != nil {
			return "", "", i18n.Errorf("err.resolve_runtimes", err)
		}
		cp, dd := portablePaths(base)
		return cp, dd, nil
	}
	if base, ok := findPortableBase(exe); ok {
		cp, dd := portablePaths(base)
		return cp, dd, nil
	}
	cfgDir, err := userConfigDir()
	if err != nil {
		return "", "", i18n.Errorf("err.user_dirs", err)
	}
	dd, err := userDataDir()
	if err != nil {
		return "", "", i18n.Errorf("err.user_dirs", err)
	}
	return filepath.Join(cfgDir, "config.toml"), dd, nil
}

// portablePaths 给出「单目录」模式下的配置与数据位置；目录名是 runtimes
// 时把配置收进 config/ 子目录（与项目目录约定一致）。
func portablePaths(base string) (configPath, dataDir string) {
	if strings.EqualFold(filepath.Base(base), "runtimes") {
		return filepath.Join(base, "config", "config.toml"), base
	}
	return filepath.Join(base, "config.toml"), base
}

func userConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mago"), nil
}

// userDataDir 返回用户级数据目录。Go 标准库没有 UserDataDir，这里按各平台
// 惯例补齐：Linux 用 XDG_DATA_HOME（默认 ~/.local/share），Windows 用
// %LOCALAPPDATA%，macOS 用 ~/Library/Application Support。
func userDataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if v := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); v != "" {
			return filepath.Join(v, "mago"), nil
		}
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "mago"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "mago"), nil
	default:
		if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" {
			return filepath.Join(v, "mago"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "mago"), nil
	}
}

// BaseDir 返回运行时数据根目录，供外部查询（例如 CLI 打印路径）。
func BaseDir() (string, error) {
	_, dataDir, err := resolveLocations()
	return dataDir, err
}

// DataDir 是 BaseDir 的语义化别名，表示下载内容、状态库、完成度记录的根目录。
func DataDir() (string, error) {
	return BaseDir()
}

// baseDirFrom 从可执行文件位置向上寻找项目根目录：优先命中 runtimes 目录，
// 其次命中 mygo.json（MyGo 开发的二进制位于 .mygo/dev/<os>-<arch>/ 下）。
// 开发模式使用独立的 runtimes/dev，不与正式版争用完成度库和下载会话。
// 都找不到时返回 false，由调用方改用用户级目录。
func baseDirFrom(exe string) string {
	if base, ok := findPortableBase(exe); ok {
		return base
	}
	return filepath.Dir(exe)
}

func findPortableBase(exe string) (string, bool) {
	start := filepath.Dir(exe)
	// MyGo 在启动时 Unset MYGO_DEV，因此不能只看环境变量，还要看路径。
	dev := os.Getenv("MYGO_DEV") == "1" || isDevExecutable(exe)
	for dir := start; ; dir = filepath.Dir(dir) {
		if strings.EqualFold(filepath.Base(dir), "runtimes") {
			return withDev(dir, dev), true
		}
		if info, err := os.Stat(filepath.Join(dir, "runtimes")); err == nil && info.IsDir() {
			return withDev(filepath.Join(dir, "runtimes"), dev), true
		}
		if _, err := os.Stat(filepath.Join(dir, "mygo.json")); err == nil {
			return withDev(filepath.Join(dir, "runtimes"), dev), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", false
}

func withDev(base string, dev bool) string {
	if dev {
		return filepath.Join(base, "dev")
	}
	return base
}

func isDevExecutable(exe string) bool {
	return strings.Contains(strings.ToLower(filepath.ToSlash(exe)), "/.mygo/dev/")
}

// DevMode 报告当前是否运行在 mygo dev 构建中。MyGo 启动时会清掉 MYGO_DEV，
// 因此同时按可执行文件路径判断。
func DevMode() bool {
	if os.Getenv("MYGO_DEV") == "1" {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return isDevExecutable(exe)
}

// Path 返回配置文件路径。便携模式下位于 runtimes/config/config.toml
// （或可执行文件同级），系统安装时位于用户配置目录。
func Path() (string, error) {
	path, _, err := resolveLocations()
	return path, err
}

// Load 读取配置。配置文件是可选的：不存在时直接使用内置默认值，不写磁盘，
// 因此在只读的安装目录（如 /opt）里也能正常启动。需要自定义时用 Init 生成模板。
// 配置项拼写错误会导致解析失败，不静默使用零值配置。
func Load(path string) (*Config, error) {
	_, dataDir, err := resolveLocations()
	if err != nil {
		return nil, err
	}
	return load(path, dataDir)
}

// Init 把默认配置模板写到 path，返回 ErrCreated 表示已生成。
// 文件已存在时不覆盖，避免冲掉用户改动。
func Init(path string) error {
	if _, err := os.Stat(path); err == nil {
		return i18n.Error("err.config_exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("err.check_config", err, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return i18n.Errorf("err.create_config_dir", err, filepath.Dir(path))
	}
	if err := os.WriteFile(path, []byte(defaultConfigTemplate()), 0o644); err != nil {
		return i18n.Errorf("err.write_config", err, path)
	}
	return ErrCreated
}

// defaults 用内置模板构造配置，保证「没有配置文件」与「生成的默认文件」等价。
func defaults(base string) (*Config, error) {
	var cfg Config
	if _, err := toml.Decode(defaultConfigTemplate(), &cfg); err != nil {
		return nil, i18n.Errorf("err.parse_config", err, "built-in defaults")
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("err.validate_config", "built-in defaults"), err)
	}
	cfg.resolvePaths(base)
	return &cfg, nil
}

// load 是带显式运行时根目录的加载实现，便于测试。
func load(path, base string) (*Config, error) {
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, i18n.Errorf("err.check_config", err, path)
		}
		return defaults(base)
	}

	var cfg Config
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return nil, i18n.Errorf("err.parse_config", err, path)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, key := range undecoded {
			keys = append(keys, key.String())
		}
		return nil, i18n.Error("err.unknown_config_keys", path, strings.Join(keys, ", "))
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("err.validate_config", path), err)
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
		return i18n.Error("err.validate.dir_empty")
	}
	if c.Download.RateLimitKB < 0 {
		return i18n.Error("err.validate.rate_negative")
	}
	if c.Network.ListenPort < 0 || c.Network.ListenPort > 65535 {
		return i18n.Error("err.validate.port")
	}
	if c.Network.MaxPeers <= 0 {
		return i18n.Error("err.validate.peers")
	}
	if c.Network.MagnetTimeoutSec <= 0 {
		return i18n.Error("err.validate.timeout")
	}
	if strings.TrimSpace(c.Storage.StateDB) == "" {
		return i18n.Error("err.validate.state_db")
	}
	if strings.TrimSpace(c.Storage.CompletionDir) == "" {
		return i18n.Error("err.validate.completion_dir")
	}
	return nil
}
