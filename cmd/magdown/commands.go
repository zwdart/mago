package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/anacrolix/torrent/metainfo"

	"mago/internal/format"
	"mago/internal/store"
)

func (a *App) add(args []string) error {
	if len(args) != 2 {
		printUsage()
		return errors.New("add 需要一个磁力链接参数")
	}
	magnet, err := metainfo.ParseMagnetUri(args[1])
	if err != nil {
		return fmt.Errorf("无效的磁力链接: %w", err)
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
	fmt.Printf("已添加任务: %s | 名称: %s\n", infohash, magnet.DisplayName)
	if existed {
		a.printDuplicateHint(existing)
	}
	return a.runDownloads()
}

func (a *App) printDuplicateHint(existing store.Task) {
	if existing.CompletedAt.IsZero() {
		fmt.Printf("提示: 该磁力已在历史记录中（累计添加 %d 次），已更新记录并继续下载；已完成的文件不会重复下载。\n",
			existing.AddCount+1)
		return
	}
	fmt.Printf("提示: 该磁力上次完成于 %s，本次会重新校验；已完成的文件不会重复下载。\n",
		existing.CompletedAt.Format(time.RFC3339))
}

func (a *App) list(args []string) error {
	if len(args) != 1 {
		printUsage()
		return errors.New("list 不接受额外参数")
	}
	tasks, err := a.st.List()
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		fmt.Println("暂无任务。使用 magdown add <magnet> 添加。")
		return nil
	}
	fmt.Printf("%-12s %-12s %8s %-12s %-25s %s\n", "INFOHASH", "状态", "进度", "速度", "添加时间", "名称")
	for _, t := range tasks {
		fmt.Printf("%-12s %-12s %7.2f%% %-12s %-25s %s\n",
			format.ShortHash(t.InfoHash), t.Status, t.Progress,
			format.HumanBytes(int64(t.DownloadRate))+"/s", t.AddedAt.Format(time.RFC3339),
			format.Truncate(t.Name, 40))
		if t.Error != "" {
			fmt.Printf("    └─ 错误: %s\n", t.Error)
		}
	}
	return nil
}

func (a *App) history(args []string) error {
	if len(args) > 2 {
		printUsage()
		return errors.New("history 最多接受一个 infohash 参数")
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
	completed := "未完成"
	if !t.CompletedAt.IsZero() {
		completed = t.CompletedAt.Format(time.RFC3339)
	}
	fmt.Printf("INFOHASH:   %s\n状态:       %s\n", t.InfoHash, t.Status)
	fmt.Printf("进度:       %.2f%% (%s/%s)\n", t.Progress,
		format.HumanBytes(t.DownloadedBytes), format.HumanBytes(t.TotalBytes))
	fmt.Printf("下载速度:   %s/s | 活跃 peer: %d\n", format.HumanBytes(int64(t.DownloadRate)), t.ActivePeers)
	fmt.Printf("添加时间:   %s\n完成时间:   %s\n添加次数:   %d\n",
		t.AddedAt.Format(time.RFC3339), completed, t.AddCount)
	fmt.Printf("磁力链接:   %s\n", t.Magnet)
	fmt.Printf("名称:       %s\n", t.Name)
	if t.Error != "" {
		fmt.Printf("错误:       %s\n", t.Error)
	}
	return nil
}

func (a *App) listHistory() error {
	tasks, err := a.st.ListHistory()
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		fmt.Println("暂无历史记录。使用 magdown add <magnet> 添加。")
		return nil
	}
	fmt.Printf("%-12s %-12s %8s %-25s %-25s %8s %s\n",
		"INFOHASH", "状态", "进度", "添加时间", "完成时间", "次数", "名称")
	for _, t := range tasks {
		completed := "-"
		if !t.CompletedAt.IsZero() {
			completed = t.CompletedAt.Format(time.RFC3339)
		}
		fmt.Printf("%-12s %-12s %7.2f%% %-25s %-25s %8d %s\n",
			format.ShortHash(t.InfoHash), t.Status, t.Progress,
			t.AddedAt.Format(time.RFC3339), completed, t.AddCount,
			format.Truncate(t.Name, 40))
	}
	return nil
}

func (a *App) resume(args []string) error {
	if len(args) != 2 {
		printUsage()
		return errors.New("resume 需要一个 infohash 参数")
	}
	infohash, err := a.st.ResolveInfoHash(args[1])
	if err != nil {
		return err
	}
	if err := a.st.SetStatus(infohash, store.StatusDownloading); err != nil {
		return err
	}
	fmt.Printf("已恢复任务: %s\n", infohash)
	return a.runDownloads()
}

func (a *App) pause(args []string) error {
	if len(args) != 2 {
		printUsage()
		return errors.New("pause 需要一个 infohash 参数")
	}
	infohash, err := a.st.ResolveInfoHash(args[1])
	if err != nil {
		return err
	}
	if err := a.st.SetStatus(infohash, store.StatusPaused); err != nil {
		return err
	}
	fmt.Printf("已暂停任务: %s（下次启动下载时不会恢复）\n", infohash)
	return nil
}
