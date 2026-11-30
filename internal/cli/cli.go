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
	cfg, err := config.Load(configPath)
	if errors.Is(err, config.ErrCreated) {
		fmt.Print(i18n.T("cli.config_created", configPath))
		return nil
	}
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
	log.Print(i18n.T("cli.config_loaded", configPath, cfg.Download.RateLimitKB))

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
