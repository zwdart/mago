// Package config 负责计算运行时数据目录并组装下载配置。
// 所有用户可调项统一保存在界面设置（SQLite settings 表）中，
// 不再读取或生成 config.toml——安装目录只读时也能正常启动。
package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"mago/internal/i18n"
	"mago/internal/netboost"
)

// 界面设置里下载参数的键名；CLI 与桌面端读同一份数据。
// 新增网络能力时只加一个键常量，FromSettings / ToSettings 各补一行即可。
const (
	KeyDownloadDir   = "downloadDir"
	KeyRateLimitKB   = "rateLimitKB"
	KeyListenPort    = "listenPort"
	KeyEnableUpload  = "enableUpload"
	KeyMaxPeers      = "maxPeers"
	KeyMagnetTimeout = "magnetTimeoutSec"
	KeySaveTorrent   = "saveTorrent"
	KeyTorrentDir    = "torrentDir"
	KeyEnableDHT     = "enableDHT"
	KeyEnablePEX     = "enablePEX"
	KeyEnablePortMap = "enablePortMapping"
	KeyAutoTrackers  = "autoTrackers"
	KeyExtraTrackers = "extraTrackers"
	// KeyDisabledTrackers 保存被活性检测停用的内置 tracker。内置清单是代码
	// 常量，不能真删，所以用持久化排除表在 AllTrackers 里过滤。
	KeyDisabledTrackers = "disabledTrackers"
)

const (
	defaultRateLimitKB = 0
	defaultListenPort  = 42069
	defaultMaxPeers    = 50
	// 新设备首次启动时 DHT 路由表为空，找 peer 可能要几分钟；给足等待窗口，
	// 并通过等待期间的进度日志让用户看到「正在寻找来源」而不是疑似卡死。
	defaultMagnetTimeout = 300
)

// Config 保存所有运行时参数。用户可调项由界面设置覆盖，其余按数据目录推导。
type Config struct {
	Download DownloadConfig
	Network  NetworkConfig
	Storage  StorageConfig
}

type DownloadConfig struct {
	Dir         string
	RateLimitKB int
}

type NetworkConfig struct {
	ListenPort       int
	EnableUpload     bool
	MaxPeers         int
	MagnetTimeoutSec int
	// 找 peer 的四条路径，全部默认开启；受限网络可按诊断建议单独关闭。
	EnableDHT         bool
	EnablePEX         bool
	EnablePortMapping bool
	AutoTrackers      bool
	ExtraTrackers     []string
	DisabledTrackers  []string
}

type StorageConfig struct {
	StateDB       string
	CompletionDir string
	SaveTorrent   *bool
	TorrentDir    string
}

// SaveTorrentEnabled 返回是否导出 .torrent 文件；未配置时默认开启。
func (c *Config) SaveTorrentEnabled() bool {
	return c.Storage.SaveTorrent == nil || *c.Storage.SaveTorrent
}

// Default 返回按数据目录展开的内置默认配置，不依赖任何外部文件。
func Default(dataDir string) *Config {
	on := true
	cfg := &Config{
		Download: DownloadConfig{RateLimitKB: defaultRateLimitKB},
		Network: NetworkConfig{
			ListenPort:        defaultListenPort,
			EnableUpload:      true,
			MaxPeers:          defaultMaxPeers,
			MagnetTimeoutSec:  defaultMagnetTimeout,
			EnableDHT:         true,
			EnablePEX:         true,
			EnablePortMapping: true,
			AutoTrackers:      true,
		},
		Storage: StorageConfig{SaveTorrent: &on},
	}
	cfg.resolvePaths(dataDir, "./downloads", "./state/state.db", "./completion", "./torrents")
	return cfg
}

// FromSettings 用界面设置覆盖默认值；缺失或非法值一律回退默认，
// 避免数据库里的脏数据让程序启动失败。
func FromSettings(all map[string]string, dataDir string) *Config {
	cfg := Default(dataDir)
	if v := strings.TrimSpace(all[KeyDownloadDir]); v != "" {
		cfg.Download.Dir = resolvePath(dataDir, v)
	}
	if v, ok := intAtLeast(all[KeyRateLimitKB], 0); ok {
		cfg.Download.RateLimitKB = v
	}
	if v, ok := intAtLeast(all[KeyListenPort], 0); ok && v <= 65535 {
		cfg.Network.ListenPort = v
	}
	if v, ok := parseBool(all[KeyEnableUpload]); ok {
		cfg.Network.EnableUpload = v
	}
	if v, ok := intAtLeast(all[KeyMaxPeers], 1); ok {
		cfg.Network.MaxPeers = v
	}
	if v, ok := intAtLeast(all[KeyMagnetTimeout], 1); ok {
		cfg.Network.MagnetTimeoutSec = v
	}
	if v, ok := parseBool(all[KeySaveTorrent]); ok {
		cfg.Storage.SaveTorrent = &v
	}
	if v := strings.TrimSpace(all[KeyTorrentDir]); v != "" {
		cfg.Storage.TorrentDir = resolvePath(dataDir, v)
	}
	if v, ok := parseBool(all[KeyEnableDHT]); ok {
		cfg.Network.EnableDHT = v
	}
	if v, ok := parseBool(all[KeyEnablePEX]); ok {
		cfg.Network.EnablePEX = v
	}
	if v, ok := parseBool(all[KeyEnablePortMap]); ok {
		cfg.Network.EnablePortMapping = v
	}
	if v, ok := parseBool(all[KeyAutoTrackers]); ok {
		cfg.Network.AutoTrackers = v
	}
	if v := netboost.ParseTrackers(all[KeyExtraTrackers]); len(v) > 0 {
		cfg.Network.ExtraTrackers = v
	}
	if v := netboost.ParseTrackers(all[KeyDisabledTrackers]); len(v) > 0 {
		cfg.Network.DisabledTrackers = v
	}
	return cfg
}

// ToSettings 把用户可调项写回界面设置的键空间，供设置界面保存。
func (c *Config) ToSettings() map[string]string {
	return map[string]string{
		KeyDownloadDir:      c.Download.Dir,
		KeyRateLimitKB:      strconv.Itoa(c.Download.RateLimitKB),
		KeyListenPort:       strconv.Itoa(c.Network.ListenPort),
		KeyEnableUpload:     strconv.FormatBool(c.Network.EnableUpload),
		KeyMaxPeers:         strconv.Itoa(c.Network.MaxPeers),
		KeyMagnetTimeout:    strconv.Itoa(c.Network.MagnetTimeoutSec),
		KeySaveTorrent:      strconv.FormatBool(c.SaveTorrentEnabled()),
		KeyTorrentDir:       c.Storage.TorrentDir,
		KeyEnableDHT:        strconv.FormatBool(c.Network.EnableDHT),
		KeyEnablePEX:        strconv.FormatBool(c.Network.EnablePEX),
		KeyEnablePortMap:    strconv.FormatBool(c.Network.EnablePortMapping),
		KeyAutoTrackers:     strconv.FormatBool(c.Network.AutoTrackers),
		KeyExtraTrackers:    strings.Join(c.Network.ExtraTrackers, "\n"),
		KeyDisabledTrackers: strings.Join(c.Network.DisabledTrackers, "\n"),
	}
}

// AllTrackers 返回本次会话要使用的 tracker 清单：内置公共清单 + 用户自定义，
// 去重后按「内置优先」排列，再排除活性检测停用的项。关闭自动补充时只用用户
// 清单；清单为空表示完全依赖 DHT。以后要换成远程可更新清单，只改这一处即可。
func (c *Config) AllTrackers() []string {
	var list []string
	if c.Network.AutoTrackers {
		list = netboost.Merge(netboost.DefaultTrackers, c.Network.ExtraTrackers)
	} else {
		list = c.Network.ExtraTrackers
	}
	return netboost.FilterDisabled(list, c.Network.DisabledTrackers)
}

func intAtLeast(v string, min int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < min {
		return 0, false
	}
	return n, true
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

// StateDB 返回状态库路径。数据目录确定后由代码推导，不再是用户配置项。
func StateDB(dataDir string) string {
	return filepath.Join(dataDir, "state", "state.db")
}

func (c *Config) resolvePaths(base, dir, stateDB, completion, torrentDir string) {
	c.Download.Dir = resolvePath(base, dir)
	c.Storage.StateDB = resolvePath(base, stateDB)
	c.Storage.CompletionDir = resolvePath(base, completion)
	c.Storage.TorrentDir = resolvePath(base, torrentDir)
}

func resolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

// resolveLocations 决定运行时数据目录。优先级如下：
//
//  1. MAGO_RUNTIMES：便携模式 / CI，全部数据放在指定目录；
//  2. 可执行文件位于含 runtimes/ 或 mygo.json 的目录树：源码 / 开发模式；
//  3. 系统安装（/opt、/usr/bin 等只读位置）：用户数据目录，遵循 XDG。
//
// 第 3 条是 Linux 安装包的关键：/opt/mago 属于 root，普通用户无权写。
func resolveLocations() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", i18n.Errorf("err.locate_exe", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return resolveLocationsFrom(exe, os.Getenv("MAGO_RUNTIMES"))
}

func resolveLocationsFrom(exe, envRuntimes string) (string, error) {
	if v := strings.TrimSpace(envRuntimes); v != "" {
		base, err := filepath.Abs(v)
		if err != nil {
			return "", i18n.Errorf("err.resolve_runtimes", err)
		}
		return base, nil
	}
	if base, ok := findPortableBase(exe); ok {
		return base, nil
	}
	dir, err := userDataDir()
	if err != nil {
		return "", i18n.Errorf("err.user_dirs", err)
	}
	return dir, nil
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

// BaseDir 返回运行时数据根目录，供外部查询。
func BaseDir() (string, error) {
	return DataDir()
}

// DataDir 是 BaseDir 的语义化别名，表示下载内容、状态库、完成度记录的根目录。
func DataDir() (string, error) {
	return resolveLocations()
}

// baseDirFrom 从可执行文件位置向上寻找项目根目录：优先命中 runtimes 目录，
// 其次命中 mygo.json（MyGo 开发的二进制位于 .mygo/dev/<os>-<arch>/ 下）。
// 开发模式使用独立的 runtimes/dev，不与正式版争用完成度库和下载会话。
// 都找不到时退化为可执行文件同级，供旧测试与独立部署参考。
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
