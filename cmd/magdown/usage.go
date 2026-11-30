package main

import "fmt"

const usage = `magdown - 磁力解析下载客户端 v1.0（Go + TOML 配置）

用法:
  magdown                      启动并续传所有 downloading 状态的任务
  magdown add <magnet>         添加磁力任务并立即开始下载
  magdown list                 列出所有任务与进度
  magdown history              列出所有磁力历史记录（最近添加在前）
  magdown history <infohash>   查看单条历史详情（含完整磁力链接）
  magdown resume <infohash>    恢复暂停/中断的任务并立即开始下载
  magdown pause <infohash>     暂停任务（infohash 可只写唯一前缀）
  magdown help                 显示本帮助

配置文件位于 runtimes/config/config.toml（独立部署时为可执行文件同级）；首次运行会自动生成。
修改配置后需重启程序；下载限速无法在运行中动态调整。
`

func printUsage() {
	fmt.Print(usage)
}
