// Package store 使用纯 Go SQLite 持久化下载任务及其进度。
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动，无需 CGO

	"mago/internal/i18n"
)

const (
	StatusDownloading = "downloading"
	StatusCompleted   = "completed"
	StatusPaused      = "paused"
)

// ErrTaskNotFound 是哨兵错误；文本在包初始化时按当前语言生成，
// 语言切换后文本不变，但 errors.Is 判断始终有效。
var ErrTaskNotFound = i18n.Error("store.not_found")

const taskColumns = `infohash, magnet, status, name, total_bytes, downloaded_bytes,
		progress, download_rate, active_peers, error, added_at, updated_at, completed_at, add_count, files, selection`

// Task 对应 SQLite 中的一条下载任务记录，同时也是一条磁力历史记录。
type Task struct {
	InfoHash        string
	Magnet          string
	Status          string
	Name            string
	TotalBytes      int64
	DownloadedBytes int64
	Progress        float64
	DownloadRate    float64
	ActivePeers     int
	Error           string
	AddedAt         time.Time
	UpdatedAt       time.Time
	CompletedAt     time.Time // 零值表示尚未完成
	AddCount        int       // 同一磁力被添加的次数
	Files           string    // 元数据就绪后的文件列表（每行一个相对路径）
	Selection       string    // 用户选择下载的文件索引（JSON 数组；空表示全部）
}

type Store struct {
	db   *sql.DB
	path string
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, i18n.Errorf("store.create_dir", err, dir)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, i18n.Errorf("store.open_db", err, path)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, i18n.Errorf("store.configure", err)
	}
	const schema = `
CREATE TABLE IF NOT EXISTS tasks (
    infohash         TEXT PRIMARY KEY,
    magnet           TEXT NOT NULL,
    status           TEXT NOT NULL CHECK(status IN ('downloading','completed','paused')),
    name             TEXT NOT NULL DEFAULT '',
    total_bytes      INTEGER NOT NULL DEFAULT 0,
    downloaded_bytes INTEGER NOT NULL DEFAULT 0,
    progress         REAL NOT NULL DEFAULT 0,
    download_rate    REAL NOT NULL DEFAULT 0,
    active_peers     INTEGER NOT NULL DEFAULT 0,
    error            TEXT NOT NULL DEFAULT '',
    added_at         INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    completed_at     INTEGER NOT NULL DEFAULT 0,
    add_count        INTEGER NOT NULL DEFAULT 1,
    files            TEXT NOT NULL DEFAULT '',
    selection        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS tasks_status_idx ON tasks(status);
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS searches (
    query TEXT PRIMARY KEY,
    used_at INTEGER NOT NULL
);`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, i18n.Errorf("store.init", err)
	}
	if err := migrateHistoryColumns(db); err != nil {
		db.Close()
		return nil, i18n.Errorf("store.migrate", err)
	}
	return &Store{db: db, path: path}, nil
}

// migrateHistoryColumns 为旧版本状态库补齐历史字段，避免升级后丢失已有数据。
func migrateHistoryColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return i18n.Errorf("store.read_schema", err)
	}
	cols := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return i18n.Errorf("store.read_column", err)
		}
		cols[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return i18n.Errorf("store.iter_columns", err)
	}
	if !cols["completed_at"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN completed_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return i18n.Errorf("store.add_column", err, "completed_at")
		}
		// 旧库没有完成时间，用最后更新时间近似回填已完成的任务。
		if _, err := db.Exec(`UPDATE tasks SET completed_at=updated_at WHERE status=? AND completed_at=0`,
			StatusCompleted); err != nil {
			return i18n.Errorf("store.backfill_completed", err)
		}
	}
	if !cols["add_count"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN add_count INTEGER NOT NULL DEFAULT 1`); err != nil {
			return i18n.Errorf("store.add_column", err, "add_count")
		}
	}
	if !cols["files"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN files TEXT NOT NULL DEFAULT ''`); err != nil {
			return i18n.Errorf("store.add_column", err, "files")
		}
	}
	if !cols["selection"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN selection TEXT NOT NULL DEFAULT ''`); err != nil {
			return i18n.Errorf("store.add_column", err, "selection")
		}
	}
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Upsert 新增任务，或覆盖已有任务的磁力链接与状态（保留首次添加时间与完成时间，累计添加次数）。
func (s *Store) Upsert(t Task) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`
INSERT INTO tasks (infohash, magnet, status, name, total_bytes, downloaded_bytes,
                   progress, download_rate, active_peers, error, added_at, updated_at,
                   completed_at, add_count, files, selection)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 1, '', '')
ON CONFLICT(infohash) DO UPDATE SET
    magnet=excluded.magnet,
    status=excluded.status,
    name=excluded.name,
    total_bytes=excluded.total_bytes,
    downloaded_bytes=0,
    progress=0,
    download_rate=0,
    active_peers=0,
    error='',
    files='',
    add_count=tasks.add_count+1,
    updated_at=excluded.updated_at`,
		t.InfoHash, t.Magnet, t.Status, t.Name, t.TotalBytes, 0,
		0, 0, 0, "", now, now)
	if err != nil {
		return i18n.Errorf("store.write_task", err, t.InfoHash)
	}
	return nil
}

func (s *Store) SetStatus(infohash, status string) error {
	now := time.Now().Unix()
	var res sql.Result
	var err error
	if status == StatusCompleted {
		res, err = s.db.Exec(`UPDATE tasks SET status=?, updated_at=?,
			completed_at=CASE WHEN completed_at=0 THEN ? ELSE completed_at END WHERE infohash=?`,
			status, now, now, infohash)
	} else {
		res, err = s.db.Exec(`UPDATE tasks SET status=?, updated_at=? WHERE infohash=?`,
			status, now, infohash)
	}
	if err != nil {
		return i18n.Errorf("store.set_status", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

func (s *Store) UpdateProgress(infohash, name string, totalBytes, downloadedBytes int64,
	progress, downloadRate float64, activePeers int, errMsg string) error {
	_, err := s.db.Exec(`
UPDATE tasks SET name=?, total_bytes=?, downloaded_bytes=?, progress=?,
                 download_rate=?, active_peers=?, error=?, updated_at=?
WHERE infohash=?`,
		name, totalBytes, downloadedBytes, progress, downloadRate, activePeers, errMsg,
		time.Now().Unix(), infohash)
	if err != nil {
		return i18n.Errorf("store.update_progress", err)
	}
	return nil
}

func (s *Store) List() ([]Task, error) {
	return s.queryTasks(`SELECT ` + taskColumns + ` FROM tasks ORDER BY added_at, infohash`)
}

// ListHistory 返回全部磁力历史记录，按添加时间倒序（最近的在前）。
func (s *Store) ListHistory() ([]Task, error) {
	return s.queryTasks(`SELECT ` + taskColumns + ` FROM tasks ORDER BY added_at DESC, infohash`)
}

// Get 按完整 infohash 查询单条记录。
func (s *Store) Get(infohash string) (Task, error) {
	tasks, err := s.queryTasks(`SELECT `+taskColumns+` FROM tasks WHERE infohash=?`, infohash)
	if err != nil {
		return Task{}, err
	}
	if len(tasks) == 0 {
		return Task{}, ErrTaskNotFound
	}
	return tasks[0], nil
}

func (s *Store) ListByStatus(status string) ([]Task, error) {
	return s.queryTasks(`SELECT `+taskColumns+` FROM tasks WHERE status=? ORDER BY added_at, infohash`, status)
}

func (s *Store) queryTasks(query string, args ...any) ([]Task, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, i18n.Errorf("store.query_task", err)
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var addedAt, updatedAt, completedAt int64
		if err := rows.Scan(&t.InfoHash, &t.Magnet, &t.Status, &t.Name,
			&t.TotalBytes, &t.DownloadedBytes, &t.Progress, &t.DownloadRate,
			&t.ActivePeers, &t.Error, &addedAt, &updatedAt, &completedAt, &t.AddCount,
			&t.Files, &t.Selection); err != nil {
			return nil, i18n.Errorf("store.read_task", err)
		}
		t.AddedAt = time.Unix(addedAt, 0)
		t.UpdatedAt = time.Unix(updatedAt, 0)
		if completedAt > 0 {
			t.CompletedAt = time.Unix(completedAt, 0)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, i18n.Errorf("store.iter_tasks", err)
	}
	return tasks, nil
}

// ResolveInfoHash 支持完整 infohash 或唯一前缀。
func (s *Store) ResolveInfoHash(input string) (string, error) {
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return "", i18n.Error("store.empty_infohash")
	}
	var full string
	err := s.db.QueryRow(`SELECT infohash FROM tasks WHERE infohash=?`, input).Scan(&full)
	if err == nil {
		return full, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", i18n.Errorf("store.query_infohash", err)
	}
	rows, err := s.db.Query(`SELECT infohash FROM tasks WHERE infohash LIKE ?`, input+"%")
	if err != nil {
		return "", i18n.Errorf("store.query_prefix", err)
	}
	defer rows.Close()
	var matches []string
	for rows.Next() {
		var ih string
		if err := rows.Scan(&ih); err != nil {
			return "", err
		}
		matches = append(matches, ih)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%w: %s", ErrTaskNotFound, input)
	case 1:
		return matches[0], nil
	default:
		return "", i18n.Error("store.ambiguous_prefix", input)
	}
}

// Path 返回状态库文件路径。
func (s *Store) Path() string { return s.path }

// Size 返回状态库及其 WAL/SHM 文件占用的总字节数。
func (s *Store) Size() int64 {
	if s.path == "" || s.path == ":memory:" {
		return 0
	}
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if st, err := os.Stat(s.path + suffix); err == nil {
			total += st.Size()
		}
	}
	return total
}

// Vacuum 整理数据库并刷新查询计划。
func (s *Store) Vacuum() error {
	if _, err := s.db.Exec(`VACUUM`); err != nil {
		return i18n.Errorf("store.vacuum", err)
	}
	_, err := s.db.Exec(`PRAGMA optimize`)
	return err
}

// Delete 删除一条任务历史记录；已下载文件与 piece 完成度记录不会被删除。
func (s *Store) Delete(infohash string) error {
	res, err := s.db.Exec(`DELETE FROM tasks WHERE infohash=?`, infohash)
	if err != nil {
		return i18n.Errorf("store.delete", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// UpdateFiles 保存元数据就绪后的文件列表。
func (s *Store) UpdateFiles(infohash, files string) error {
	_, err := s.db.Exec(`UPDATE tasks SET files=?, updated_at=? WHERE infohash=?`,
		files, time.Now().Unix(), infohash)
	if err != nil {
		return i18n.Errorf("store.save_files", err)
	}
	return nil
}

// UpdateSelection 保存用户勾选的文件索引（JSON 数组）。
// 传空字符串表示恢复为“全部文件”。
func (s *Store) UpdateSelection(infohash, selection string) error {
	_, err := s.db.Exec(`UPDATE tasks SET selection=?, updated_at=? WHERE infohash=?`,
		selection, time.Now().Unix(), infohash)
	if err != nil {
		return i18n.Errorf("store.save_selection", err)
	}
	return nil
}

// Search 按名称、磁力链接、infohash 或文件列表模糊搜索任务。
func (s *Store) Search(query string) ([]Task, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return s.ListHistory()
	}
	like := "%" + q + "%"
	return s.queryTasks(`SELECT `+taskColumns+` FROM tasks
		WHERE name LIKE ? OR magnet LIKE ? OR infohash LIKE ? OR files LIKE ?
		ORDER BY added_at DESC, infohash`, like, like, like, like)
}

// Counts 返回各状态的任务数量。
func (s *Store) Counts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM tasks GROUP BY status`)
	if err != nil {
		return nil, i18n.Errorf("store.counts", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Settings 返回全部 UI 设置。
func (s *Store) Settings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, i18n.Errorf("store.read_settings", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetSetting 写入一个 UI 设置项。
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	if err != nil {
		return i18n.Errorf("store.save_setting", err, key)
	}
	return nil
}

// AddSearch 记录一次搜索词，保留最近 8 条。
func (s *Store) AddSearch(query string) error {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	now := time.Now().UnixNano()
	if _, err := s.db.Exec(`INSERT INTO searches(query, used_at) VALUES(?, ?)
		ON CONFLICT(query) DO UPDATE SET used_at=excluded.used_at`, q, now); err != nil {
		return i18n.Errorf("store.save_search", err)
	}
	_, err := s.db.Exec(`DELETE FROM searches WHERE query NOT IN
		(SELECT query FROM searches ORDER BY used_at DESC, rowid DESC LIMIT 8)`)
	return err
}

// Searches 返回最近使用过的搜索词。
func (s *Store) Searches() ([]string, error) {
	rows, err := s.db.Query(`SELECT query FROM searches ORDER BY used_at DESC, rowid DESC LIMIT 8`)
	if err != nil {
		return nil, i18n.Errorf("store.read_searches", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var q string
		if err := rows.Scan(&q); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// ClearSearches 清空最近搜索词。
func (s *Store) ClearSearches() error {
	_, err := s.db.Exec(`DELETE FROM searches`)
	return err
}
