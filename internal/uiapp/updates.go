package uiapp

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
)

var (
	checkForUpdates    = updater.CheckForUpdates
	updateChecks       = updater.AutomaticChecks
	setUpdateChecks    = updater.SetAutomaticChecks
	updateDownloads    = updater.AutomaticDownloads
	setUpdateDownloads = updater.SetAutomaticDownloads
	lastUpdateCheck    = updater.LastCheck
)

const releasesURL = "https://github.com/zwdart/mago/releases/latest"

func (a *app) useUpdater() {
	mygo.Use(native.New(updater.Options{Language: updaterLanguage()}))
	a.updates = true
	a.canSelfUpdate = mygo.Updater.Enabled()
	updater.OnChange(func() {
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
	})
}

func (a *app) checkUpdates() {
	if a.canSelfUpdate {
		checkForUpdates()
		return
	}
	a.openReleases()
}

func (a *app) openReleases() {
	if err := mygo.Shell.OpenExternal(releasesURL); err != nil {
		mygo.Dialog.Error(tr("dialog.error.releases_title"), tr("dialog.error.releases_body", releasesURL))
	}
}
