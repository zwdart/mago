// magdown 是 mago 的纯命令行兼容入口。
package main

import (
	"fmt"
	"os"

	"mago/internal/cli"
	"mago/internal/i18n"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("cli.error_prefix"), err)
		os.Exit(1)
	}
}
