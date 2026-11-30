package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"mago/internal/config"
	"mago/internal/downloader"
	"mago/internal/store"
)

// App 持有命令执行所需的配置与状态库。
type App struct {
	cfg *config.Config
	st  *store.Store
}

// run 完成启动初始化并分发命令；main 只负责调用它。
func run(args []string) {
	log.SetFlags(log.LstdFlags)
	if isHelp(args) {
		printUsage()
		return
	}

	configPath, err := config.Path()
	if err != nil {
		fatal(err)
	}
	cfg, err := config.Load(configPath)
	if errors.Is(err, config.ErrCreated) {
		fmt.Printf("已生成 %s，请按需修改后重新运行。\n", configPath)
		return
	}
	if err != nil {
		fatal(err)
	}
	log.Printf("已加载配置: %s（限速 %d KB/s；修改配置需重启生效）", configPath, cfg.Download.RateLimitKB)

	st, err := store.Open(cfg.Storage.StateDB)
	if err != nil {
		fatal(err)
	}
	defer st.Close()

	app := &App{cfg: cfg, st: st}
	if err := app.dispatch(args); err != nil {
		fatal(err)
	}
}

func isHelp(args []string) bool {
	return len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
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
		printUsage()
		return fmt.Errorf("未知命令: %s", args[0])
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
