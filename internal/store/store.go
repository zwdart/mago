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
)

const (
	StatusDownloading = "downloading"
	StatusCompleted   = "completed"
	StatusPaused      = "paused"
)

var ErrTaskNotFound = errors.New("任务不存在")

const taskColumns = `infohash, magnet, status, name, total_bytes, downloaded_bytes,
		progress, download_rate, active_peers, error, added_at, updated_at, completed_at, add_count`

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
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建状态库目录 %s 失败: %w", dir, err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开状态库 %s 失败: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("配置状态库失败: %w", err)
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
    add_count        INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS tasks_status_idx ON tasks(status);`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化状态库失败: %w", err)
	}
	if err := migrateHistoryColumns(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("升级状态库历史字段失败: %w", err)
	}
	return &Store{db: db}, nil
}

// migrateHistoryColumns 为旧版本状态库补齐历史字段，避免升级后丢失已有数据。
func migrateHistoryColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return fmt.Errorf("读取 tasks 表结构失败: %w", err)
	}
	cols := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("读取字段定义失败: %w", err)
		}
		cols[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历字段定义失败: %w", err)
	}
	if !cols["completed_at"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN completed_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("添加 completed_at 失败: %w", err)
		}
		// 旧库没有完成时间，用最后更新时间近似回填已完成的任务。
		if _, err := db.Exec(`UPDATE tasks SET completed_at=updated_at WHERE status=? AND completed_at=0`,
			StatusCompleted); err != nil {
			return fmt.Errorf("回填旧记录完成时间失败: %w", err)
		}
	}
	if !cols["add_count"] {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN add_count INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("添加 add_count 失败: %w", err)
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
                   completed_at, add_count)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 1)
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
    add_count=tasks.add_count+1,
    updated_at=excluded.updated_at`,
		t.InfoHash, t.Magnet, t.Status, t.Name, t.TotalBytes, 0,
		0, 0, 0, "", now, now)
	if err != nil {
		return fmt.Errorf("写入任务 %s 失败: %w", t.InfoHash, err)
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
		return fmt.Errorf("更新任务状态失败: %w", err)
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
		return fmt.Errorf("更新任务进度失败: %w", err)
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
		return nil, fmt.Errorf("查询任务失败: %w", err)
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var addedAt, updatedAt, completedAt int64
		if err := rows.Scan(&t.InfoHash, &t.Magnet, &t.Status, &t.Name,
			&t.TotalBytes, &t.DownloadedBytes, &t.Progress, &t.DownloadRate,
			&t.ActivePeers, &t.Error, &addedAt, &updatedAt, &completedAt, &t.AddCount); err != nil {
			return nil, fmt.Errorf("读取任务记录失败: %w", err)
		}
		t.AddedAt = time.Unix(addedAt, 0)
		t.UpdatedAt = time.Unix(updatedAt, 0)
		if completedAt > 0 {
			t.CompletedAt = time.Unix(completedAt, 0)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历任务记录失败: %w", err)
	}
	return tasks, nil
}

// ResolveInfoHash 支持完整 infohash 或唯一前缀。
func (s *Store) ResolveInfoHash(input string) (string, error) {
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return "", errors.New("infohash 不能为空")
	}
	var full string
	err := s.db.QueryRow(`SELECT infohash FROM tasks WHERE infohash=?`, input).Scan(&full)
	if err == nil {
		return full, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("查询 infohash 失败: %w", err)
	}
	rows, err := s.db.Query(`SELECT infohash FROM tasks WHERE infohash LIKE ?`, input+"%")
	if err != nil {
		return "", fmt.Errorf("查询 infohash 前缀失败: %w", err)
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
		return "", fmt.Errorf("infohash 前缀 %s 匹配了 %d 个任务，请使用更完整的前缀", input, len(matches))
	}
}
