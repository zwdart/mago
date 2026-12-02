// Package cli 实现 mago 的命令行子命令，供 mago 与 magdown 两个入口复用。
package cli

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"mago/internal/config"
	"mago/internal/downloader"
	"mago/internal/i18n"
	"mago/internal/store"
)

// PrintUsage 输出当前语言的帮助文本。
func PrintUsage() { fmt.Print(i18n.T("cli.usage")) }

// IsHelp 判断参数是否为帮助请求。
func IsHelp(args []string) bool {
	return len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help")
}

type App struct {
	cfg *config.Config
	st  *store.Store
}

// Run 执行一次命令行会话；无参数时启动命令行下载会话。
func Run(args []string) error {
	log.SetFlags(log.LstdFlags)
	if IsHelp(args) {
		PrintUsage()
		return nil
	}
	// 配置统一保存在界面设置（SQLite settings 表）里；启动时先算出数据目录，
	// 打开状态库，再从同一张表读取下载参数。全程不读写任何配置文件。
	dataDir, err := config.DataDir()
	if err != nil {
		return err
	}
	st, err := store.Open(config.StateDB(dataDir))
	if err != nil {
		return err
	}
	defer st.Close()
	all, err := st.Settings()
	if err != nil {
		return err
	}
	cfg := config.FromSettings(all, dataDir)
	// 桌面界面里选择的语言也作用于 CLI；MAGO_LANG 环境变量仍优先。
	applySavedLanguage(all)
	if len(args) > 0 && args[0] == "config" {
		return runConfigCommand(dataDir, cfg, args[1:])
	}
	// doctor 独立于下载会话：不打印启动日志，保证 --json 输出是纯 JSON。
	if len(args) > 0 && args[0] == "doctor" {
		return runDoctor(dataDir, cfg, st, args[1:])
	}
	log.Print(i18n.T("cli.settings_loaded", cfg.Download.RateLimitKB))

	app := &App{cfg: cfg, st: st}
	return app.dispatch(args)
}

func applySavedLanguage(all map[string]string) {
	if lang := strings.TrimSpace(all["language"]); lang != "" {
		i18n.Init(lang)
	}
}

func (a *App) dispatch(args []string) error {
	if len(args) == 0 {
		return a.runDownloads()
	}
	switch args[0] {
	case "add":
		return a.add(args)
	case "list":
		return a.list(args)
	case "history":
		return a.history(args)
	case "resume":
		return a.resume(args)
	case "pause":
		return a.pause(args)
	default:
		PrintUsage()
		return i18n.Error("cli.unknown_command", args[0])
	}
}

func (a *App) runDownloads() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	session, err := downloader.New(ctx, a.cfg, a.st)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Run(ctx)
}

// runConfigCommand 处理 mago config：显示数据目录与当前生效的下载设置。
// 不再有 config init / 生成文件这一步，所有参数都在界面设置里改。
func runConfigCommand(dataDir string, cfg *config.Config, args []string) error {
	if len(args) > 0 {
		PrintUsage()
		return i18n.Error("cli.unknown_command", "config "+args[0])
	}
	fmt.Print(i18n.T("cli.config_info", dataDir, cfg.Download.Dir,
		cfg.Download.RateLimitKB, cfg.Network.ListenPort))
	return nil
}
