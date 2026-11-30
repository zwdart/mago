// mago 桌面应用入口：MyGo 打包工具从项目根目录构建。
// 命令行统一入口位于 cmd/mago，纯 CLI 兼容入口位于 cmd/magdown。
package main

import (
	"fmt"
	"os"

	"mago/internal/i18n"
	"mago/internal/uiapp"
)

func main() {
	if err := uiapp.Run(); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("cli.error_prefix"), err)
		os.Exit(1)
	}
}
