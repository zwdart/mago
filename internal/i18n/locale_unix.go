//go:build !windows

package i18n

// systemLocale 在非 Windows 平台返回空：LANG / LC_* 环境变量已足够，
// 由 detect 统一处理，避免引入平台相关依赖。
func systemLocale() string { return "" }
