package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/anacrolix/torrent/metainfo"

	"mago/internal/format"
	"mago/internal/i18n"
	"mago/internal/store"
)

func (a *App) add(args []string) error {
	if len(args) != 2 {
		PrintUsage()
		return i18n.Error("cli.add.need_arg")
	}
	magnet, err := metainfo.ParseMagnetUri(args[1])
	if err != nil {
		return i18n.Error("cli.add.invalid", err)
	}
	infohash := magnet.InfoHash.HexString()
	existing, err := a.st.Get(infohash)
	existed := err == nil
	if err != nil && !errors.Is(err, store.ErrTaskNotFound) {
		return err
	}
	task := store.Task{
		InfoHash: infohash,
		Magnet:   args[1],
		Status:   store.StatusDownloading,
		Name:     magnet.DisplayName,
	}
	if err := a.st.Upsert(task); err != nil {
		return err
	}
	fmt.Print(i18n.T("cli.add.added", infohash, magnet.DisplayName))
	if existed {
		a.printDuplicateHint(existing)
	}
	return a.runDownloads()
}

func (a *App) printDuplicateHint(existing store.Task) {
	if existing.CompletedAt.IsZero() {
		fmt.Print(i18n.T("cli.add.dup_unfinished", existing.AddCount+1))
		return
	}
	fmt.Print(i18n.T("cli.add.dup_completed", existing.CompletedAt.Format(time.RFC3339)))
}

func (a *App) list(args []string) error {
	if len(args) != 1 {
		PrintUsage()
		return i18n.Error("cli.list.need_no_args")
	}
	tasks, err := a.st.List()
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		fmt.Println(i18n.T("cli.list.empty"))
		return nil
	}
	fmt.Printf(i18n.T("cli.list.header"),
		i18n.T("cli.col.infohash"), i18n.T("cli.col.status"), i18n.T("cli.col.progress"),
		i18n.T("cli.col.speed"), i18n.T("cli.col.added"), i18n.T("cli.col.name"))
	for _, t := range tasks {
		fmt.Printf(i18n.T("cli.list.row"),
			format.ShortHash(t.InfoHash), i18n.Status(t.Status), t.Progress,
			format.HumanBytes(int64(t.DownloadRate))+"/s", t.AddedAt.Format(time.RFC3339),
			format.Truncate(t.Name, 40))
		if t.Error != "" {
			fmt.Print(i18n.T("cli.list.error", t.Error))
		}
	}
	return nil
}

func (a *App) history(args []string) error {
	if len(args) > 2 {
		PrintUsage()
		return i18n.Error("cli.history.too_many")
	}
	if len(args) == 2 {
		return a.showHistory(args[1])
	}
	return a.listHistory()
}

func (a *App) showHistory(input string) error {
	infohash, err := a.st.ResolveInfoHash(input)
	if err != nil {
		return err
	}
	t, err := a.st.Get(infohash)
	if err != nil {
		return err
	}
	completed := i18n.T("cli.history.incomplete")
	if !t.CompletedAt.IsZero() {
		completed = t.CompletedAt.Format(time.RFC3339)
	}
	fmt.Print(i18n.T("cli.history.detail_header", t.InfoHash, i18n.Status(t.Status)))
	fmt.Print(i18n.T("cli.history.detail_progress", t.Progress,
		format.HumanBytes(t.DownloadedBytes), format.HumanBytes(t.TotalBytes)))
	fmt.Print(i18n.T("cli.history.detail_speed",
		format.HumanBytes(int64(t.DownloadRate)), t.ActivePeers))
	fmt.Print(i18n.T("cli.history.detail_times",
		t.AddedAt.Format(time.RFC3339), completed, t.AddCount))
	fmt.Print(i18n.T("cli.history.detail_magnet", t.Magnet))
	fmt.Print(i18n.T("cli.history.detail_name", t.Name))
	if t.Error != "" {
		fmt.Printf("%-12s %s\n", i18n.T("cli.col.error")+":", t.Error)
	}
	return nil
}

func (a *App) listHistory() error {
	tasks, err := a.st.ListHistory()
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		fmt.Println(i18n.T("cli.history.empty"))
		return nil
	}
	fmt.Printf(i18n.T("cli.history.header"),
		i18n.T("cli.col.infohash"), i18n.T("cli.col.status"), i18n.T("cli.col.progress"),
		i18n.T("cli.col.added"), i18n.T("cli.col.completed"), i18n.T("cli.col.count"),
		i18n.T("cli.col.name"))
	for _, t := range tasks {
		completed := "-"
		if !t.CompletedAt.IsZero() {
			completed = t.CompletedAt.Format(time.RFC3339)
		}
		fmt.Printf(i18n.T("cli.history.row"),
			format.ShortHash(t.InfoHash), i18n.Status(t.Status), t.Progress,
			t.AddedAt.Format(time.RFC3339), completed, t.AddCount,
			format.Truncate(t.Name, 40))
	}
	return nil
}

func (a *App) resume(args []string) error {
	if len(args) != 2 {
		PrintUsage()
		return i18n.Error("cli.resume.need_arg")
	}
	infohash, err := a.st.ResolveInfoHash(args[1])
	if err != nil {
		return err
	}
	if err := a.st.SetStatus(infohash, store.StatusDownloading); err != nil {
		return err
	}
	fmt.Print(i18n.T("cli.resume.done", infohash))
	return a.runDownloads()
}

func (a *App) pause(args []string) error {
	if len(args) != 2 {
		PrintUsage()
		return i18n.Error("cli.pause.need_arg")
	}
	infohash, err := a.st.ResolveInfoHash(args[1])
	if err != nil {
		return err
	}
	if err := a.st.SetStatus(infohash, store.StatusPaused); err != nil {
		return err
	}
	fmt.Print(i18n.T("cli.pause.done", infohash))
	return nil
}
