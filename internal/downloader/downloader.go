// Package downloader 负责按配置组装 BT 客户端、启动磁力任务并上报进度。
package downloader

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"golang.org/x/time/rate"

	"mago/internal/config"
	"mago/internal/format"
	"mago/internal/store"
)

const rateLimitBurst = 1024 * 1024 // 限速 burst 固定为 1 MB（来自规划要求）

type trackedTorrent struct {
	task    store.Task
	t       *torrent.Torrent
	mu      sync.Mutex
	gotInfo bool
	failed  bool

	// TorrentStats 没有直接的 DownloadRate 字段，
	// 用每秒 UsefulData 字节增量计算瞬时下载速率。
	lastBytes int64
	lastTime  time.Time
	rate      float64
}

// Session 表示一次下载会话：一个 BT 客户端 + 一组下载任务。
type Session struct {
	cfg        *config.Config
	store      *store.Store
	client     *torrent.Client
	completion storage.PieceCompletion
	ctx        context.Context

	mu       sync.Mutex
	running  []*trackedTorrent
	failures atomic.Int32
}

// New 按 TOML 配置组装 BT 客户端。
func New(ctx context.Context, cfg *config.Config, st *store.Store) (*Session, error) {
	if err := os.MkdirAll(cfg.Download.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建下载目录 %s 失败: %w", cfg.Download.Dir, err)
	}

	// anacrolix/torrent 的 NewSqlitePieceCompletion 带 cgo build tag，
	// 纯 Go（CGO_ENABLED=0）下不可用；使用内置 Bolt 后端持久化 piece 完成度，
	// 其 Close 方法会先把缓冲的变更刷写到底层存储，保证正常退出后能续传。
	completion, err := storage.NewBoltPieceCompletion(cfg.Storage.CompletionDir)
	if err != nil {
		return nil, fmt.Errorf("初始化 piece 完成度存储 %s 失败: %w", cfg.Storage.CompletionDir, err)
	}

	tc := torrent.NewDefaultClientConfig()
	tc.DataDir = cfg.Download.Dir
	tc.ListenPort = cfg.Network.ListenPort
	tc.NoUpload = !cfg.Network.EnableUpload
	tc.EstablishedConnsPerTorrent = cfg.Network.MaxPeers
	// 使用新版推荐构造器替代已弃用的 NewFileWithCompletion。
	tc.DefaultStorage = storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   cfg.Download.Dir,
		PieceCompletion: completion,
	})

	// 限速只能通过 rate.Limiter 在构造客户端时设置，运行期无法动态调整；修改需重启。
	if cfg.Download.RateLimitKB > 0 {
		limit := rate.Limit(cfg.Download.RateLimitKB * 1024)
		tc.DownloadRateLimiter = rate.NewLimiter(limit, rateLimitBurst)
	}

	client, err := torrent.NewClient(tc)
	if err != nil {
		completion.Close()
		return nil, fmt.Errorf("创建 BT 客户端失败: %w", err)
	}
	return &Session{
		cfg:        cfg,
		store:      st,
		client:     client,
		completion: completion,
		ctx:        ctx,
	}, nil
}

// Close 关闭 BT 客户端并刷写 piece 完成度记录。
func (s *Session) Close() {
	if s.client != nil {
		for _, err := range s.client.Close() {
			if err != nil {
				log.Printf("关闭 BT 客户端时出错: %v", err)
			}
		}
	}
	if s.completion != nil {
		if err := s.completion.Close(); err != nil {
			log.Printf("关闭 piece 完成度存储时出错: %v", err)
		}
	}
}

// Run 启动所有 downloading 状态的任务，并每秒输出进度直到全部结束或收到退出信号。
func (s *Session) Run(ctx context.Context) error {
	tasks, err := s.store.ListByStatus(store.StatusDownloading)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		fmt.Println("没有需要下载或恢复的任务。")
		return nil
	}
	fmt.Printf("启动 %d 个下载任务（Ctrl+C 退出，已完成 piece 会在下次启动时自动跳过）\n", len(tasks))
	for _, task := range tasks {
		s.addTask(task)
	}

	completed := make(map[string]bool)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("收到退出信号：任务状态保持 downloading，下次运行将自动续传。")
			return nil
		case <-ticker.C:
			s.mu.Lock()
			snapshot := append([]*trackedTorrent(nil), s.running...)
			s.mu.Unlock()

			for _, tr := range snapshot {
				tr.mu.Lock()
				failed, gotInfo := tr.failed, tr.gotInfo
				tr.mu.Unlock()
				if failed || !gotInfo {
					continue
				}

				stats := tr.t.Stats()
				length := tr.t.Length()
				downloaded := length - tr.t.BytesMissing()
				progress := 0.0
				if length > 0 {
					progress = float64(downloaded) / float64(length) * 100
				}
				now := time.Now()
				bytesNow := stats.BytesReadUsefulData.Int64()
				if !tr.lastTime.IsZero() {
					if elapsed := now.Sub(tr.lastTime).Seconds(); elapsed > 0 {
						tr.rate = float64(bytesNow-tr.lastBytes) / elapsed
					}
				}
				tr.lastBytes, tr.lastTime = bytesNow, now

				short := format.ShortHash(tr.task.InfoHash)
				log.Printf("[%s] 进度 %.2f%% (%s/%s) | 下载速度 %s/s | 活跃 peer %d",
					short, progress, format.HumanBytes(downloaded), format.HumanBytes(length),
					format.HumanBytes(int64(tr.rate)), stats.ActivePeers)
				if err := s.store.UpdateProgress(tr.task.InfoHash, tr.t.Name(), length, downloaded,
					progress, tr.rate, stats.ActivePeers, ""); err != nil {
					log.Printf("保存任务 %s 进度失败: %v", short, err)
				}

				select {
				case <-tr.t.Complete().On():
					if !completed[tr.task.InfoHash] {
						completed[tr.task.InfoHash] = true
						if err := s.store.SetStatus(tr.task.InfoHash, store.StatusCompleted); err != nil {
							log.Printf("标记任务 %s 完成失败: %v", short, err)
						}
						log.Printf("[%s] 下载完成: %s", short, tr.t.Name())
					}
				default:
				}
			}
			if len(completed)+int(s.failures.Load()) >= len(tasks) {
				return nil
			}
		}
	}
}

func (s *Session) addTask(task store.Task) {
	t, err := s.client.AddMagnet(task.Magnet)
	if err != nil {
		log.Printf("[%s] 添加磁力失败: %v", format.ShortHash(task.InfoHash), err)
		s.failures.Add(1)
		_ = s.store.UpdateProgress(task.InfoHash, task.Name, 0, 0, 0, 0, 0, err.Error())
		return
	}
	tr := &trackedTorrent{task: task, t: t}
	s.mu.Lock()
	s.running = append(s.running, tr)
	s.mu.Unlock()
	go s.waitForInfo(tr)
}

func (s *Session) waitForInfo(tr *trackedTorrent) {
	timeout := time.Duration(s.cfg.Network.MagnetTimeoutSec) * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	short := format.ShortHash(tr.task.InfoHash)
	select {
	case <-tr.t.GotInfo():
		tr.mu.Lock()
		tr.gotInfo = true
		tr.mu.Unlock()

		tr.t.SetMaxEstablishedConns(s.cfg.Network.MaxPeers)
		files := tr.t.Files()
		log.Printf("[%s] 元数据已获取 | 总大小 %s | 文件数 %d | 名称: %s",
			short, format.HumanBytes(tr.t.Length()), len(files), tr.t.Name())
		for i, f := range files {
			if i >= 20 {
				log.Printf("[%s] ... 其余 %d 个文件不在列表中显示", short, len(files)-i)
				break
			}
			log.Printf("[%s] (%s) | 文件: %s", short, format.HumanBytes(f.Length()), f.Path())
		}
		s.exportTorrent(tr)
		tr.t.DownloadAll()
	case <-timer.C:
		log.Printf("[%s] 等待磁力元数据超时（%v），本次跳过该任务", short, timeout)
		tr.mu.Lock()
		tr.failed = true
		tr.mu.Unlock()
		s.failures.Add(1)
		_ = s.store.UpdateProgress(tr.task.InfoHash, tr.task.Name, 0, 0, 0, 0, 0, "获取磁力元数据超时")
	case <-s.ctx.Done():
	}
}

// exportTorrent 在元数据就绪后导出 .torrent 文件。
// 导出失败只记录日志，不影响下载流程。
func (s *Session) exportTorrent(tr *trackedTorrent) {
	if !s.cfg.SaveTorrentEnabled() {
		return
	}
	mi := tr.t.Metainfo()
	short := format.ShortHash(tr.task.InfoHash)
	path, err := saveTorrentFile(s.cfg.Storage.TorrentDir, tr.task.InfoHash, &mi)
	if err != nil {
		log.Printf("[%s] 导出种子文件失败: %v", short, err)
		return
	}
	log.Printf("[%s] 种子文件已保存: %s", short, path)
}

// saveTorrentFile 原子写入种子文件；同名文件已存在且非空时直接复用。
func saveTorrentFile(dir, infoHash string, mi *metainfo.MetaInfo) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建种子目录 %s 失败: %w", dir, err)
	}
	target := filepath.Join(dir, sanitizeFileName(infoHash)+".torrent")
	if st, err := os.Stat(target); err == nil && st.Size() > 0 {
		return target, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("检查种子文件 %s 失败: %w", target, err)
	}

	tmp := target + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("创建临时种子文件 %s 失败: %w", tmp, err)
	}
	if err := mi.Write(f); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf("写入种子文件 %s 失败: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("关闭种子文件 %s 失败: %w", tmp, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("保存种子文件 %s 失败: %w", target, err)
	}
	return target, nil
}

// sanitizeFileName 保证 infohash 不会被拼成路径穿越或非法文件名。
func sanitizeFileName(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
			return r
		default:
			return '_'
		}
	}, s)
}
