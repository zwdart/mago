#!/usr/bin/env bash
# 下载功能统一入口：封装 magdown 的任务管理与续传命令。
# 可执行文件默认取 runtimes/bin/magdown[.exe]，也可通过 MAGDOWN_BIN 覆盖。

set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$script_dir/.."

host_os="$(go env GOOS 2>/dev/null || echo unknown)"
case "$host_os" in
  mingw*|msys*|cygwin*) host_os="windows" ;;
esac
bin_suffix=""
if [[ "$host_os" == "windows" ]]; then
  bin_suffix=".exe"
fi

default_bin="runtimes/bin/mago${bin_suffix}"
bin="${MAGDOWN_BIN:-$default_bin}"

usage() {
  cat <<'EOF'
用法: scripts/download.sh <命令> [参数]

下载任务管理：
  add <magnet>          添加磁力并立即开始下载（重复添加会提示）
  list | status         列出任务、状态、进度与速度
  history [infohash]    列出历史，或查看单条详情（含完整磁力链接）
  resume <infohash>     恢复暂停/中断的任务并立即下载
  pause <infohash>      暂停任务（对当前会话不热生效）
  start | all           无参数启动，续传所有 downloading 状态的任务
  config                显示当前使用的配置文件路径
  help                  显示帮助

说明：
  <infohash> 支持唯一前缀。下载文件、状态库和完成度记录都在 runtimes/ 下。
  默认调用 runtimes/bin/mago[.exe]；若二进制不存在，请先执行 scripts/dev.sh build。
EOF
}

die() {
  printf '错误: %s\n' "$*" >&2
  exit 1
}

require_bin() {
  if [[ ! -x "$bin" ]]; then
    die "找不到可执行文件: $bin（先执行 scripts/dev.sh build）"
  fi
}

need_args() {
  local expected="$1"
  local actual="$2"
  local command_name="$3"
  if [[ "$actual" -ne "$expected" ]]; then
    usage
    die "$command_name 需要 $expected 个参数，实际收到 $actual 个"
  fi
}

run_magdown() {
  require_bin
  "$bin" "$@"
}

show_config() {
  require_bin
  local parent
  parent="$(cd "$(dirname "$bin")" && pwd)"
  if [[ "$(basename "$parent")" == "bin" && -d "$(dirname "$parent")/config" ]]; then
    printf '%s\n' "$(dirname "$parent")/config/config.toml"
    return
  fi
  printf '%s\n' "$(dirname "$bin")/config.toml"
}

case "${1:-help}" in
  add)
    need_args 2 "$#" add
    run_magdown add "$2"
    ;;
  list|status)
    need_args 1 "$#" "${1}"
    run_magdown list
    ;;
  history)
    if [[ "$#" -gt 2 ]]; then
      usage
      die "history 最多接受一个 infohash 参数"
    fi
    if [[ "$#" -eq 2 ]]; then
      run_magdown history "$2"
    else
      run_magdown history
    fi
    ;;
  resume)
    need_args 2 "$#" resume
    run_magdown resume "$2"
    ;;
  pause)
    need_args 2 "$#" pause
    run_magdown pause "$2"
    ;;
  start|all)
    need_args 1 "$#" "${1}"
    run_magdown
    ;;
  config)
    need_args 1 "$#" config
    show_config
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    usage
    die "未知命令: $1"
    ;;
esac
