// Package cli 实现 mago 的命令行子命令，供 mago 与 magdown 两个入口复用。
package cli

import (
	"context"
	"errors"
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
	configPath, err := config.Path()
	if err != nil {
		return err
	}
	// config 子命令只碰配置路径，不需要打开状态库——数据库所在目录不可写时
	// 也能用 mago config 查看路径或生成模板。
	if len(args) > 0 && args[0] == "config" {
		return runConfigCommand(configPath, args[1:])
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.Storage.StateDB)
	if err != nil {
		return err
	}
	defer st.Close()
	// 桌面界面里选择的语言也作用于 CLI；MAGO_LANG 环境变量仍优先。
	applySavedLanguage(st)
	if _, statErr := os.Stat(configPath); errors.Is(statErr, os.ErrNotExist) {
		log.Print(i18n.T("cli.config_defaults"))
	} else {
		log.Print(i18n.T("cli.config_loaded", configPath, cfg.Download.RateLimitKB))
	}

	app := &App{cfg: cfg, st: st}
	return app.dispatch(args)
}

func applySavedLanguage(st *store.Store) {
	all, err := st.Settings()
	if err != nil {
		return
	}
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

// runConfigCommand 处理 mago config [info|path|init]。
// 配置文件是可选的：没有文件时程序用内置默认值运行，init 只是显式生成模板。
func runConfigCommand(path string, args []string) error {
	sub := "info"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "info":
		dataDir, err := config.DataDir()
		if err != nil {
			return err
		}
		status := i18n.T("cli.config.status_present")
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			status = i18n.T("cli.config.status_missing")
		}
		fmt.Print(i18n.T("cli.config.info", path, dataDir, status))
		return nil
	case "path":
		fmt.Println(path)
		return nil
	case "init":
		err := config.Init(path)
		if errors.Is(err, config.ErrCreated) {
			fmt.Print(i18n.T("cli.config_created", path))
			return nil
		}
		return err
	default:
		PrintUsage()
		return i18n.Error("cli.config.unknown", sub)
	}
}
