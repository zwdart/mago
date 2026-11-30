package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreTaskLifecycle(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	tasks, err := store.List()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("初始任务列表应为空: %v, %v", tasks, err)
	}

	task := Task{
		InfoHash: "0123456789abcdef0123456789abcdef01234567",
		Magnet:   "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
		Status:   StatusDownloading,
		Name:     "test",
	}
	if err := store.Upsert(task); err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(task); err != nil {
		t.Fatalf("重复添加应被视为更新: %v", err)
	}

	resolved, err := store.ResolveInfoHash("0123456789")
	if err != nil || resolved != task.InfoHash {
		t.Fatalf("前缀解析失败: %s, %v", resolved, err)
	}
	if _, err := store.ResolveInfoHash("deadbeef"); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("不存在的 infohash 应返回 ErrTaskNotFound，得到 %v", err)
	}

	if err := store.UpdateProgress(task.InfoHash, "test-name", 100, 25, 25, 1024, 3, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.SetStatus(task.InfoHash, StatusPaused); err != nil {
		t.Fatal(err)
	}
	tasks, err = store.ListByStatus(StatusPaused)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("暂停任务查询失败: %v, %v", tasks, err)
	}
	got := tasks[0]
	if got.Name != "test-name" || got.TotalBytes != 100 || got.DownloadedBytes != 25 ||
		got.Progress != 25 || got.DownloadRate != 1024 || got.ActivePeers != 3 {
		t.Fatalf("进度字段持久化错误: %+v", got)
	}

	if err := store.SetStatus(task.InfoHash, StatusDownloading); err != nil {
		t.Fatal(err)
	}
	tasks, err = store.ListByStatus(StatusDownloading)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("恢复下载任务查询失败: %v, %v", tasks, err)
	}
	if err := store.SetStatus("ffff", StatusPaused); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("更新不存在的任务应返回 ErrTaskNotFound，得到 %v", err)
	}
}

func TestHistoryTracksDuplicatesAndCompletion(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	first := Task{
		InfoHash: "1111111111111111111111111111111111111111",
		Magnet:   "magnet:?xt=urn:btih:1111111111111111111111111111111111111111",
		Status:   StatusDownloading,
		Name:     "first",
	}
	second := Task{
		InfoHash: "2222222222222222222222222222222222222222",
		Magnet:   "magnet:?xt=urn:btih:2222222222222222222222222222222222222222",
		Status:   StatusDownloading,
		Name:     "second",
	}
	for _, task := range []Task{first, second, first} {
		if err := store.Upsert(task); err != nil {
			t.Fatal(err)
		}
	}
	// 固定添加时间，避免同一秒内排序受执行速度影响。
	for _, item := range []struct {
		hash string
		at   int64
	}{{first.InfoHash, 100}, {second.InfoHash, 200}} {
		if _, err := store.db.Exec(`UPDATE tasks SET added_at=? WHERE infohash=?`, item.at, item.hash); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetStatus(first.InfoHash, StatusCompleted); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(first.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	if got.AddCount != 2 {
		t.Fatalf("重复添加次数错误: %d", got.AddCount)
	}
	if got.CompletedAt.IsZero() {
		t.Fatal("完成时间未记录")
	}
	if got.AddedAt.Before(time.Unix(0, 0)) {
		t.Fatalf("添加时间异常: %v", got.AddedAt)
	}

	history, err := store.ListHistory()
	if err != nil || len(history) != 2 {
		t.Fatalf("历史记录查询失败: %v, %v", history, err)
	}
	if history[0].InfoHash != second.InfoHash {
		t.Fatalf("历史记录应按添加时间倒序，首条为 %s", history[0].InfoHash)
	}
	if history[1].AddCount != 2 || history[1].CompletedAt.IsZero() {
		t.Fatalf("历史记录缺少统计字段: %+v", history[1])
	}
}

func TestOpenMigratesLegacySchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE tasks (
		infohash TEXT PRIMARY KEY, magnet TEXT NOT NULL,
		status TEXT NOT NULL, name TEXT NOT NULL DEFAULT '',
		total_bytes INTEGER NOT NULL DEFAULT 0, downloaded_bytes INTEGER NOT NULL DEFAULT 0,
		progress REAL NOT NULL DEFAULT 0, download_rate REAL NOT NULL DEFAULT 0,
		active_peers INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '',
		added_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`INSERT INTO tasks (infohash, magnet, status, name, added_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "abc", "magnet:?xt=urn:btih:abc", StatusCompleted, "old", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatalf("旧库应能自动迁移: %v", err)
	}
	defer store.Close()
	got, err := store.Get("abc")
	if err != nil {
		t.Fatal(err)
	}
	if got.AddCount != 1 {
		t.Fatalf("迁移后的添加次数错误: %+v", got)
	}
	if got.Selection != "" {
		t.Fatalf("旧库迁移后文件选择应为空（表示全部）: %+v", got)
	}
	if got.CompletedAt.IsZero() || !got.CompletedAt.Equal(time.Unix(2, 0)) {
		t.Fatalf("旧库已完成任务的完成时间应从 updated_at 回填: %+v", got)
	}
	if err := store.SetStatus("abc", StatusCompleted); err != nil {
		t.Fatal(err)
	}
	got, err = store.Get("abc")
	if err != nil || !got.CompletedAt.Equal(time.Unix(2, 0)) {
		t.Fatalf("重复标记完成不应覆盖首次完成时间: %+v, %v", got, err)
	}
}

func TestUIHelpers(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	task := Task{InfoHash: "abc123", Magnet: "magnet:?xt=urn:btih:abc123&dn=release", Status: StatusDownloading, Name: "release"}
	if err := store.Upsert(task); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateFiles(task.InfoHash, "release/file.bin\nrelease/readme.txt"); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(task.InfoHash)
	if err != nil || got.Files == "" {
		t.Fatalf("文件列表未保存: %+v, %v", got, err)
	}
	if err := store.UpdateSelection(task.InfoHash, "[1,3]"); err != nil {
		t.Fatal(err)
	}
	got, err = store.Get(task.InfoHash)
	if err != nil || got.Selection != "[1,3]" {
		t.Fatalf("文件选择未保存: %+v, %v", got, err)
	}

	found, err := store.Search("readme")
	if err != nil || len(found) != 1 {
		t.Fatalf("文件列表搜索失败: %v, %v", found, err)
	}
	counts, err := store.Counts()
	if err != nil || counts[StatusDownloading] != 1 {
		t.Fatalf("任务统计失败: %v, %v", counts, err)
	}

	if err := store.SetSetting("appearance", "dark"); err != nil {
		t.Fatal(err)
	}
	settings, err := store.Settings()
	if err != nil || settings["appearance"] != "dark" {
		t.Fatalf("设置持久化失败: %v, %v", settings, err)
	}

	for _, q := range []string{"one", "two", "three"} {
		if err := store.AddSearch(q); err != nil {
			t.Fatal(err)
		}
	}
	searches, err := store.Searches()
	if err != nil || len(searches) != 3 || searches[0] != "three" {
		t.Fatalf("搜索历史顺序错误: %v, %v", searches, err)
	}
	if err := store.ClearSearches(); err != nil {
		t.Fatal(err)
	}

	if err := store.Vacuum(); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(task.InfoHash); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(task.InfoHash); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("删除后应查不到任务: %v", err)
	}
}
