package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/egoist/mygo"

	"mago/internal/store"
)

func (a *app) importMagnets() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win,
		Title:  tr("files.import_title"),
		Filters: []mygo.FileFilter{
			{Name: tr("files.filter_name"), Extensions: []string{"txt", "md"}},
		},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	path := paths[0]
	go func() {
		data, err := os.ReadFile(path)
		if err != nil {
			a.post(func() { a.say(tr("files.read_fail", err.Error())) })
			return
		}
		added, skipped, invalid := 0, 0, 0
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "magnet:") {
				continue
			}
			magnet, err := metainfo.ParseMagnetUri(line)
			if err != nil {
				invalid++
				continue
			}
			infohash := magnet.InfoHash.HexString()
			if _, err := a.st.Get(infohash); err == nil {
				skipped++
				continue
			} else if !errors.Is(err, store.ErrTaskNotFound) {
				invalid++
				continue
			}
			if err := a.addMagnet(line); err != nil {
				invalid++
				continue
			}
			added++
		}
		a.post(func() {
			a.reloadTasks()
			a.say(tr("files.import_done", added, skipped, invalid))
		})
	}()
}

func (a *app) exportMagnets() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       tr("files.export_title"),
		DefaultPath: filepath.Join(home, "mago-magnets.txt"),
		Filters: []mygo.FileFilter{
			{Name: tr("files.filter_name"), Extensions: []string{"txt"}},
		},
	})
	if err != nil || path == "" {
		return
	}
	tasks, err := a.st.ListHistory()
	if err != nil {
		a.say(err.Error())
		return
	}
	var b strings.Builder
	b.WriteString(tr("files.header"))
	for _, task := range tasks {
		b.WriteString(task.Magnet)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		a.say(tr("files.export_fail", err.Error()))
		return
	}
	a.say(tr("files.exported", len(tasks)))
}
