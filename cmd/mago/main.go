// mago 是磁力下载客户端的统一入口：默认启动桌面界面，子命令使用 CLI。
package main

import (
	"fmt"
	"os"

	"mago/internal/cli"
	"mago/internal/i18n"
	"mago/internal/uiapp"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "ui" || args[0] == "gui" || args[0] == "--ui" {
		if err := uiapp.Run(); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("cli.error_prefix"), err)
			os.Exit(1)
		}
		return
	}
	if args[0] == "start" {
		args = nil
	}
	if err := cli.Run(args); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("cli.error_prefix"), err)
		os.Exit(1)
	}
}
