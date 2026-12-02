package cli

import (
	"context"
	"fmt"
	"os"

	"mago/internal/config"
	"mago/internal/diagnose"
	"mago/internal/i18n"
	"mago/internal/store"
)

// runDoctor 执行网络自检。它不启动 BT 会话，因此不会占用监听端口，
// 也不会与正在运行的桌面端冲突；加上 --json 可直接把报告交给脚本处理。
func runDoctor(dataDir string, cfg *config.Config, st *store.Store, args []string) error {
	jsonOut := false
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonOut = true
		default:
			return i18n.Error("cli.doctor.unknown", arg)
		}
	}

	env := diagnose.Env{
		DataDir: dataDir,
		Config:  cfg,
		Tasks: func() (int, int) {
			tasks, err := st.List()
			if err != nil {
				return 0, 0
			}
			failed := 0
			for _, task := range tasks {
				if task.Error != "" {
					failed++
				}
			}
			return len(tasks), failed
		},
	}
	report := diagnose.NewRegistry().Run(context.Background(), env)

	if jsonOut {
		data, err := report.JSON()
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	fmt.Print(report.Text())
	if report.Verdict() != diagnose.StatusOK {
		fmt.Fprintln(os.Stderr, i18n.T("cli.doctor.hint"))
	}
	return nil
}
