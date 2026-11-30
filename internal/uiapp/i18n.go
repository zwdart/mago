package uiapp

import (
	"strings"

	"mago/internal/i18n"
)

// tr 是 uiapp 包内的翻译快捷函数，避免每个文件重复 import。
func tr(key string, args ...any) string { return i18n.T(key, args...) }

// knownScope 判断视图标识是否合法（用于恢复上次选择的视图）。
func knownScope(s string) bool {
	switch s {
	case scopeAll, scopeDownloading, scopeCompleted, scopePaused, scopeToday, scopeSearch:
		return true
	}
	return false
}

// scopeTitle 返回视图对应的本地化标题。
func scopeTitle(s string) string {
	switch s {
	case scopeAll:
		return tr("scope.all")
	case scopeDownloading:
		return tr("scope.downloading")
	case scopeCompleted:
		return tr("scope.completed")
	case scopePaused:
		return tr("scope.paused")
	case scopeToday:
		return tr("scope.today")
	case scopeSearch:
		return tr("scope.search")
	default:
		return tr("scope.all")
	}
}

// applyLanguage 切换界面语言并同步重建随语言变化的原生资源（菜单、托盘），
// 然后保存设置并刷新全部窗口。
func (a *app) applyLanguage(code string) {
	if !i18n.SetLanguage(code) {
		return
	}
	a.settings.Language = i18n.Current()
	if a.win != nil {
		a.setMenu()
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	a.changed()
}

// updaterLanguage 把当前界面语言映射到 MyGo 更新器支持的语言标签。
func updaterLanguage() string {
	if strings.HasPrefix(strings.ToLower(i18n.Current()), "en") {
		return "en"
	}
	return "zh-Hans"
}
