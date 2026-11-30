#!/usr/bin/env bash
# 通用构建、调试、检查与打包脚本。
# 所有命令都在 mago/ 项目根目录执行，产物统一放到 runtimes/bin 或 dist。

set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$script_dir/.."

bin_dir="runtimes/bin"
dist_dir="dist"

host_os="$(go env GOOS 2>/dev/null || echo unknown)"
host_arch="$(go env GOARCH 2>/dev/null || echo unknown)"
case "$host_os" in
  mingw*|msys*|cygwin*) host_os="windows" ;;
esac

bin_suffix=""
if [[ "$host_os" == "windows" ]]; then
  bin_suffix=".exe"
fi

main_bin="$bin_dir/mago${bin_suffix}"
compat_bin="$bin_dir/magdown${bin_suffix}"
debug_bin="$bin_dir/mago.debug${bin_suffix}"
compat_debug_bin="$bin_dir/magdown.debug${bin_suffix}"

usage() {
  cat <<'EOF'
用法: scripts/dev.sh <命令>

通用构建、调试与打包：
  build              构建发布版 mago 与 magdown 到 runtimes/bin/（-trimpath -ldflags="-s -w"）
  debug              构建带调试符号的两个版本到 runtimes/bin/
  test               运行 go test ./...
  vet                运行 go vet ./...
  fmt                格式化 cmd/ 与 internal/ 下的 Go 代码
  fmt-check          检查格式，不修改文件
  tidy               执行 go mod tidy
  check              依次执行 fmt-check、test、vet、build
  ui-dev [参数]      用 MyGo 开发模式运行桌面界面（参数透传给 mygo dev）
  ui-build [参数]    用 MyGo 打包桌面应用（产物在 build/）
  clean              仅清理 runtimes/bin 下的二进制与 dist/，不删除下载数据
  package [version]  构建并打包为 dist/mago_<version>_<os>_<arch>.tar.gz
  help               显示帮助

环境变量：
  GOOS / GOARCH       package 命令的目标平台，默认取本机
  EXTRA_LDFLAGS       追加到 -ldflags，默认空
EOF
}

die() {
  printf '错误: %s\n' "$*" >&2
  exit 1
}

ensure_go() {
  command -v go >/dev/null 2>&1 || die "未找到 go，请确认 Go 已安装并加入 PATH"
}

build_flags=(-trimpath)
ldflags="-s -w"
if [[ -n "${EXTRA_LDFLAGS:-}" ]]; then
  ldflags="$ldflags ${EXTRA_LDFLAGS}"
fi
build_flags+=("-ldflags=$ldflags")

build() {
  ensure_go
  mkdir -p "$bin_dir"
  CGO_ENABLED=0 go build "${build_flags[@]}" -o "$main_bin" ./cmd/mago
  CGO_ENABLED=0 go build "${build_flags[@]}" -o "$compat_bin" ./cmd/magdown
  printf '已构建: %s 和 %s\n' "$main_bin" "$compat_bin"
}

debug() {
  ensure_go
  mkdir -p "$bin_dir"
  CGO_ENABLED=0 go build -o "$debug_bin" ./cmd/mago
  CGO_ENABLED=0 go build -o "$compat_debug_bin" ./cmd/magdown
  printf '已构建调试版: %s 和 %s\n' "$debug_bin" "$compat_debug_bin"
}

run_test() {
  ensure_go
  CGO_ENABLED=0 go test ./...
}

run_vet() {
  ensure_go
  CGO_ENABLED=0 go vet ./...
}

run_fmt() {
  gofmt -w ./cmd ./internal
}

fmt_check() {
  local files
  files="$(gofmt -l ./cmd ./internal)"
  if [[ -n "$files" ]]; then
    printf '以下文件需要格式化:\n%s\n' "$files" >&2
    return 1
  fi
  printf '格式检查通过\n'
}

run_tidy() {
  ensure_go
  go mod tidy
}

check_all() {
  fmt_check
  run_test
  run_vet
  build
}

ui_dev() {
  ensure_go
  go tool mygo dev "$@"
}

ui_build() {
  ensure_go
  go tool mygo build "$@"
}

clean_artifacts() {
  rm -f \
    "$bin_dir/mago" "$bin_dir/mago.exe" \
    "$bin_dir/magdown" "$bin_dir/magdown.exe" \
    "$bin_dir/mago.debug" "$bin_dir/mago.debug.exe" \
    "$bin_dir/magdown.debug" "$bin_dir/magdown.debug.exe"
  rm -rf "$dist_dir"
  printf '已清理构建产物（未删除配置、数据库或下载文件）\n'
}

package() {
  ensure_go
  local version="${2:-dev}"
  local sanitized="${version//[^A-Za-z0-9._-]/_}"
  local target_os="${GOOS:-$host_os}"
  local target_arch="${GOARCH:-$host_arch}"
  local target_suffix=""
  if [[ "$target_os" == "windows" ]]; then
    target_suffix=".exe"
  fi

  local stage="$dist_dir/.stage_${sanitized}_${target_os}_${target_arch}"
  local archive="$dist_dir/mago_${sanitized}_${target_os}_${target_arch}.tar.gz"

  rm -rf "$stage"
  mkdir -p "$stage"

  GOOS="$target_os" GOARCH="$target_arch" CGO_ENABLED=0 \
    go build "${build_flags[@]}" -o "$stage/mago${target_suffix}" ./cmd/mago
  GOOS="$target_os" GOARCH="$target_arch" CGO_ENABLED=0 \
    go build "${build_flags[@]}" -o "$stage/magdown${target_suffix}" ./cmd/magdown
  cp README.md config.toml.example "$stage/"

  mkdir -p "$dist_dir"
  tar -czf "$archive" -C "$stage" .
  rm -rf "$stage"
  printf '已打包: %s\n' "$archive"
}

case "${1:-help}" in
  build) build ;;
  debug) debug ;;
  test) run_test ;;
  vet) run_vet ;;
  fmt) run_fmt ;;
  fmt-check) fmt_check ;;
  tidy) run_tidy ;;
  check|all) check_all ;;
  ui-dev) shift; ui_dev "$@" ;;
  ui-build) shift; ui_build "$@" ;;
  clean) clean_artifacts ;;
  package) package "$@" ;;
  help|-h|--help) usage ;;
  *)
    usage
    die "未知命令: $1"
    ;;
esac
