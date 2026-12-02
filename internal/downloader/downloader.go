// Package downloader 负责按配置组装 BT 客户端、启动磁力任务并上报进度。
package downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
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
	"mago/internal/i18n"
	"mago/internal/netboost"
	"mago/internal/store"
)

const rateLimitBurst = 1024 * 1024 // 限速 burst 固定为 1 MB（来自规划要求）

// FileEntry 是供 UI 展示的一个可选文件。Index 对应 torrent.Files() 的下标。
type FileEntry struct {
	Index  int
	Path   string
	Length int64
}

type trackedTorrent struct {
	task        store.Task
	t           *torrent.Torrent
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	gotInfo     bool
	failed      bool
	finished    bool   // 已完成，后续 tick 不再重复上报进度日志
	pending     bool   // 元数据已就绪，等待用户选择文件
	selection   string // 用户选择的文件索引 JSON；空表示全部
	trackers    int    // 已注入的 tracker 数，供网络诊断显示
	boostedWith string // 已注入清单的指纹，避免重复追加

	// TorrentStats 没有直接的 DownloadRate 字段，
	// 用每秒 UsefulData 字节增量计算瞬时下载速率。
	lastBytes int64
	lastTime  time.Time
	rate      float64
}

// Observer 接收下载过程中的事件。UI 用它把后台状态送回主线程。
type Observer struct {
	OnTask     func(store.Task)
	OnLog      func(string)
	OnFiles    func(infohash, name string, files []FileEntry)
	OnComplete func(infohash, name string)
	OnError    func(infohash, message string)
}

// Session 表示一次下载会话：一个 BT 客户端 + 一组下载任务。
type Session struct {
	cfg        *config.Config
	store      *store.Store
	client     *torrent.Client
	completion storage.PieceCompletion
	ctx        context.Context
	observer   Observer

	mu       sync.Mutex
	running  []*trackedTorrent
	failures atomic.Int32
}

// New 按 TOML 配置组装 BT 客户端。
func New(ctx context.Context, cfg *config.Config, st *store.Store) (*Session, error) {
	if err := os.MkdirAll(cfg.Download.Dir, 0o755); err != nil {
		return nil, i18n.Errorf("err.create_download_dir", err, cfg.Download.Dir)
	}

	// anacrolix/torrent 的 NewSqlitePieceCompletion 带 cgo build tag，
	// 纯 Go（CGO_ENABLED=0）下不可用；使用内置 Bolt 后端持久化 piece 完成度，
	// 其 Close 方法会先把缓冲的变更刷写到底层存储，保证正常退出后能续传。
	completion, err := storage.NewBoltPieceCompletion(cfg.Storage.CompletionDir)
	if err != nil {
		return nil, i18n.Errorf("err.init_completion", err, cfg.Storage.CompletionDir)
	}

	tc := torrent.NewDefaultClientConfig()
	tc.DataDir = cfg.Download.Dir
	tc.ListenPort = cfg.Network.ListenPort
	tc.NoUpload = !cfg.Network.EnableUpload
	tc.EstablishedConnsPerTorrent = cfg.Network.MaxPeers
	// 找 peer 的四条路径显式按设置开关，便于诊断结果与用户设置一一对应。
	// DHT / PEX / UPnP 端口映射默认全开；受限网络可在设置里单独关闭。
	tc.NoDHT = !cfg.Network.EnableDHT
	tc.DisablePEX = !cfg.Network.EnablePEX
	tc.NoDefaultPortForwarding = !cfg.Network.EnablePortMapping
	// 元数据来源（tracker / DHT）的等待窗口与总超时保持一致，避免 1 分钟
	// 的库默认值让慢速 DHT 提前放弃。
	tc.MetainfoSourcesTimeout = time.Duration(cfg.Network.MagnetTimeoutSec) * time.Second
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
		return nil, i18n.Errorf("err.create_client", err)
	}
	return &Session{
		cfg:        cfg,
		store:      st,
		client:     client,
		completion: completion,
		ctx:        ctx,
	}, nil
}

// SetObserver 注册事件回调；UI 用它刷新列表和发送通知。
func (s *Session) SetObserver(o Observer) {
	s.observer = o
}

// Add 把一个任务加入当前会话，元数据就绪后按已保存的选择（默认全部）开始下载。
// 重复 infohash 会被忽略。
func (s *Session) Add(task store.Task) error {
	if s.Has(task.InfoHash) {
		return nil
	}
	return s.addTaskOpts(task, false)
}

// AddPending 添加一个任务但暂不下载：元数据就绪后通过 Observer.OnFiles
// 把文件列表交给 UI，等用户确认后再调用 StartSelected。
func (s *Session) AddPending(task store.Task) error {
	if s.Has(task.InfoHash) {
		return nil
	}
	return s.addTaskOpts(task, true)
}

// Has 返回任务是否已在当前会话中。
func (s *Session) Has(infohash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, tr := range s.running {
		if strings.EqualFold(tr.task.InfoHash, infohash) {
			return true
		}
	}
	return false
}

// Remove 把任务从当前会话中移除，不动数据库和已下载文件。
func (s *Session) Remove(infohash string) {
	s.mu.Lock()
	var target *trackedTorrent
	kept := s.running[:0]
	for _, tr := range s.running {
		if strings.EqualFold(tr.task.InfoHash, infohash) {
			target = tr
			continue
		}
		kept = append(kept, tr)
	}
	s.running = kept
	s.mu.Unlock()
	if target == nil {
		return
	}
	if target.cancel != nil {
		target.cancel()
	}
	if target.t != nil {
		target.t.Drop()
	}
}

func (s *Session) emitTask(t store.Task) {
	if s.observer.OnTask != nil {
		s.observer.OnTask(t)
	}
}

func (s *Session) emitLog(msg string) {
	log.Print(msg)
	if s.observer.OnLog != nil {
		s.observer.OnLog(msg)
	}
}

func (s *Session) emitFiles(infohash, name string, files []FileEntry) {
	if s.observer.OnFiles != nil {
		s.observer.OnFiles(infohash, name, files)
	}
}

func (s *Session) emitError(infohash, message string) {
	if s.observer.OnError != nil {
		s.observer.OnError(infohash, message)
	}
}

// Close 关闭 BT 客户端并刷写 piece 完成度记录。
func (s *Session) Close() {
	s.mu.Lock()
	for _, tr := range s.running {
		if tr.cancel != nil {
			tr.cancel()
		}
	}
	s.mu.Unlock()
	if s.client != nil {
		for _, err := range s.client.Close() {
			if err != nil {
				log.Print(i18n.T("log.close_client_fail", err))
			}
		}
	}
	if s.completion != nil {
		if err := s.completion.Close(); err != nil {
			log.Print(i18n.T("log.close_completion_fail", err))
		}
	}
}

// Run 启动所有 downloading 状态的任务，并在全部结束或收到退出信号后返回。
func (s *Session) Run(ctx context.Context) error {
	return s.run(ctx, false)
}

// RunUI 供桌面界面使用：任务全部结束后仍保持会话，等待用户添加新任务。
func (s *Session) RunUI(ctx context.Context) error {
	return s.run(ctx, true)
}

func (s *Session) run(ctx context.Context, keepAlive bool) error {
	tasks, err := s.store.ListByStatus(store.StatusDownloading)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		msg := i18n.T("log.no_tasks")
		fmt.Println(msg)
		s.emitLog(msg)
		if !keepAlive {
			return nil
		}
	} else {
		msg := i18n.T("log.start_tasks", len(tasks))
		fmt.Println(msg)
		s.emitLog(msg)
		for _, task := range tasks {
			if err := s.addTask(task); err != nil {
				s.emitError(task.InfoHash, err.Error())
			}
		}
	}

	completed := make(map[string]bool)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			msg := i18n.T("log.exit_signal")
			log.Println(msg)
			s.emitLog(msg)
			return nil
		case <-ticker.C:
			s.mu.Lock()
			snapshot := append([]*trackedTorrent(nil), s.running...)
			s.mu.Unlock()

			for _, tr := range snapshot {
				tr.mu.Lock()
				failed, gotInfo, finished, pending := tr.failed, tr.gotInfo, tr.finished, tr.pending
				tr.mu.Unlock()
				if failed || !gotInfo || finished || pending {
					continue
				}

				stats := tr.t.Stats()
				length, downloaded, progress, selectedComplete := selectedStats(tr)
				now := time.Now()
				bytesNow := stats.BytesReadUsefulData.Int64()
				if !tr.lastTime.IsZero() {
					if elapsed := now.Sub(tr.lastTime).Seconds(); elapsed > 0 {
						tr.rate = float64(bytesNow-tr.lastBytes) / elapsed
					}
				}
				tr.lastBytes, tr.lastTime = bytesNow, now

				short := format.ShortHash(tr.task.InfoHash)
				msg := i18n.T("log.progress", short, progress,
					format.HumanBytes(downloaded), format.HumanBytes(length),
					format.HumanBytes(int64(tr.rate)), stats.ActivePeers)
				s.emitLog(msg)
				if err := s.store.UpdateProgress(tr.task.InfoHash, tr.t.Name(), length, downloaded,
					progress, tr.rate, stats.ActivePeers, ""); err != nil {
					log.Print(i18n.T("log.save_progress_fail", short, err))
				}

				snapshotTask := tr.task
				snapshotTask.Name = tr.t.Name()
				snapshotTask.TotalBytes = length
				snapshotTask.DownloadedBytes = downloaded
				snapshotTask.Progress = progress
				snapshotTask.DownloadRate = tr.rate
				snapshotTask.ActivePeers = stats.ActivePeers
				snapshotTask.Error = ""
				s.emitTask(snapshotTask)

				if selectedComplete && !completed[tr.task.InfoHash] {
					completed[tr.task.InfoHash] = true
					tr.mu.Lock()
					tr.finished = true
					tr.mu.Unlock()
					if err := s.store.SetStatus(tr.task.InfoHash, store.StatusCompleted); err != nil {
						log.Print(i18n.T("log.mark_complete_fail", short, err))
					}
					msg := i18n.T("log.complete", short, tr.t.Name())
					s.emitLog(msg)
					if s.observer.OnComplete != nil {
						s.observer.OnComplete(tr.task.InfoHash, tr.t.Name())
					}
					snapshotTask.Status = store.StatusCompleted
					snapshotTask.Progress = 100
					s.emitTask(snapshotTask)
				}
			}
			if !keepAlive && len(completed)+int(s.failures.Load()) >= len(tasks) {
				return nil
			}
		}
	}
}

func (s *Session) addTask(task store.Task) error {
	return s.addTaskOpts(task, false)
}

func (s *Session) addTaskOpts(task store.Task, pending bool) error {
	short := format.ShortHash(task.InfoHash)
	// 磁力链接常常不带 tracker；在加入会话时补上公共清单，让新设备不必
	// 等 DHT 路由表慢慢建立。原始链接仍按用户输入持久化，不做改写。
	list := s.cfg.AllTrackers()
	boosted, added := netboost.Boost(task.Magnet, list)
	t, err := s.client.AddMagnet(boosted)
	if err != nil {
		msg := i18n.T("log.add_magnet_fail", short, err)
		log.Print(msg)
		s.failures.Add(1)
		_ = s.store.UpdateProgress(task.InfoHash, task.Name, 0, 0, 0, 0, 0, err.Error())
		s.emitError(task.InfoHash, err.Error())
		return err
	}
	if added > 0 {
		s.emitLog(i18n.T("log.trackers_added", short, added))
	}
	taskCtx, cancel := context.WithCancel(s.ctx)
	tr := &trackedTorrent{
		task:        task,
		t:           t,
		ctx:         taskCtx,
		cancel:      cancel,
		pending:     pending,
		selection:   task.Selection,
		trackers:    netboost.Count(boosted),
		boostedWith: trackerFingerprint(list),
	}
	s.mu.Lock()
	s.running = append(s.running, tr)
	s.mu.Unlock()
	go s.waitForInfo(tr)
	return nil
}

func (s *Session) waitForInfo(tr *trackedTorrent) {
	timeout := time.Duration(s.cfg.Network.MagnetTimeoutSec) * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	short := format.ShortHash(tr.task.InfoHash)
	// 新设备的 DHT 冷启动可能要几分钟；期间每 30 秒报一次「正在寻找来源」，
	// 避免界面看起来像卡死，也让网络诊断有可观察的状态。
	progress := time.NewTicker(30 * time.Second)
	defer progress.Stop()
	started := time.Now()

	for {
		select {
		case <-tr.t.GotInfo():
			tr.mu.Lock()
			tr.gotInfo = true
			tr.mu.Unlock()

			tr.t.SetMaxEstablishedConns(s.cfg.Network.MaxPeers)
			files := tr.t.Files()
			s.emitLog(i18n.T("log.metadata", short, format.HumanBytes(tr.t.Length()),
				len(files), tr.t.Name()))

			var fileLines []string
			entries := make([]FileEntry, 0, len(files))
			for i, f := range files {
				entries = append(entries, FileEntry{Index: i, Path: f.Path(), Length: f.Length()})
				if i >= 200 {
					break
				}
				fileLines = append(fileLines, f.Path())
				if i < 20 {
					s.emitLog(i18n.T("log.file_item", short, format.HumanBytes(f.Length()), f.Path()))
				}
			}
			if len(files) > 20 {
				s.emitLog(i18n.T("log.files_more", short, len(files)-20))
			}
			filesText := strings.Join(fileLines, "\n")
			if err := s.store.UpdateFiles(tr.task.InfoHash, filesText); err != nil {
				log.Print(i18n.T("log.save_files_fail", short, err))
			}
			tr.task.Files = filesText
			tr.task.Name = tr.t.Name()
			tr.task.TotalBytes = tr.t.Length()
			s.emitTask(tr.task)

			s.exportTorrent(tr)

			tr.mu.Lock()
			pending := tr.pending
			tr.mu.Unlock()
			if pending {
				s.emitLog(i18n.T("log.wait_selection", short, len(files)))
				s.emitFiles(tr.task.InfoHash, tr.t.Name(), entries)
			} else {
				s.applySelection(tr)
			}
			return
		case <-progress.C:
			snap := s.Snapshot()
			s.emitLog(i18n.T("log.searching_peers", short,
				int(time.Since(started).Seconds()), snap.DHTNodes, snap.ActivePeers))
		case <-timer.C:
			msg := i18n.T("log.timeout", short, timeout)
			s.emitLog(msg)
			tr.mu.Lock()
			tr.failed = true
			tr.mu.Unlock()
			s.failures.Add(1)
			errMsg := i18n.T("err.metadata_timeout")
			_ = s.store.UpdateProgress(tr.task.InfoHash, tr.task.Name, 0, 0, 0, 0, 0, errMsg)
			s.emitError(tr.task.InfoHash, errMsg)
			return
		case <-tr.ctx.Done():
			return
		}
	}
}

// BoostTrackers 在不清空现有任务的前提下，把当前 tracker 清单追加到会话内
// 所有任务上。用于用户新增自定义 tracker 后「立即补充来源」，无需重启。
func (s *Session) BoostTrackers() int {
	list := s.cfg.AllTrackers()
	if s.client == nil || len(list) == 0 {
		return 0
	}
	fingerprint := trackerFingerprint(list)
	s.mu.Lock()
	running := append([]*trackedTorrent(nil), s.running...)
	s.mu.Unlock()
	count := 0
	for _, tr := range running {
		if tr.t == nil {
			continue
		}
		tr.mu.Lock()
		if tr.boostedWith == fingerprint {
			tr.mu.Unlock()
			continue
		}
		tr.boostedWith = fingerprint
		tr.trackers = len(list)
		tr.mu.Unlock()
		tr.t.AddTrackers([][]string{list})
		count++
	}
	return count
}

func (s *Session) find(infohash string) *trackedTorrent {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, tr := range s.running {
		if strings.EqualFold(tr.task.InfoHash, infohash) {
			return tr
		}
	}
	return nil
}

// Files 返回当前会话中某个任务的文件列表与已选中的文件下标。
// 尚未获取元数据时会返回错误；selection 为空表示全部选中。
func (s *Session) Files(infohash string) ([]FileEntry, []int, error) {
	tr := s.find(infohash)
	if tr == nil {
		return nil, nil, i18n.Error("err.task_not_in_session")
	}
	tr.mu.Lock()
	gotInfo, selection := tr.gotInfo, tr.selection
	tr.mu.Unlock()
	if !gotInfo {
		return nil, nil, i18n.Error("err.metadata_not_ready")
	}

	files := tr.t.Files()
	entries := make([]FileEntry, 0, len(files))
	for i, f := range files {
		entries = append(entries, FileEntry{Index: i, Path: f.Path(), Length: f.Length()})
	}
	want := wantedFiles(selection, len(files))
	selected := make([]int, 0, len(want))
	for i := range want {
		selected = append(selected, i)
	}
	sort.Ints(selected)
	return entries, selected, nil
}

// StartSelected 按用户勾选的文件开始（或调整）下载，并持久化选择。
func (s *Session) StartSelected(infohash string, indexes []int) error {
	tr := s.find(infohash)
	if tr == nil {
		return i18n.Error("err.task_not_in_session")
	}
	tr.mu.Lock()
	if !tr.gotInfo {
		tr.mu.Unlock()
		return i18n.Error("err.metadata_not_ready")
	}
	files := tr.t.Files()
	valid := make([]int, 0, len(indexes))
	seen := make(map[int]bool, len(indexes))
	for _, i := range indexes {
		if i >= 0 && i < len(files) && !seen[i] {
			seen[i] = true
			valid = append(valid, i)
		}
	}
	if len(valid) == 0 {
		tr.mu.Unlock()
		return i18n.Error("err.need_one_file")
	}
	selection := encodeSelection(valid)
	tr.selection = selection
	tr.pending = false
	tr.mu.Unlock()

	if err := s.store.UpdateSelection(infohash, selection); err != nil {
		return err
	}
	s.applySelection(tr)
	s.emitLog(i18n.T("log.start_selected", format.ShortHash(infohash), len(valid)))
	return nil
}

func (s *Session) applySelection(tr *trackedTorrent) {
	tr.mu.Lock()
	selection := tr.selection
	tr.mu.Unlock()

	files := tr.t.Files()
	want := wantedFiles(selection, len(files))
	for i, f := range files {
		if want[i] {
			f.Download()
		} else {
			f.SetPriority(torrent.PiecePriorityNone)
		}
	}
}

func encodeSelection(indexes []int) string {
	cp := append([]int(nil), indexes...)
	sort.Ints(cp)
	out := cp[:0]
	for _, i := range cp {
		if len(out) == 0 || i != out[len(out)-1] {
			out = append(out, i)
		}
	}
	data, _ := json.Marshal(out)
	return string(data)
}

func decodeSelection(raw string) []int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []int
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// wantedFiles 把持久化的选择展开成文件下标集合；空选择表示全部文件。
func wantedFiles(selection string, count int) map[int]bool {
	want := make(map[int]bool, count)
	if strings.TrimSpace(selection) == "" {
		for i := 0; i < count; i++ {
			want[i] = true
		}
		return want
	}
	for _, i := range decodeSelection(selection) {
		if i >= 0 && i < count {
			want[i] = true
		}
	}
	return want
}

// selectedStats 只统计用户选中的文件，避免部分下载时百分比永远到不了 100%。
func selectedStats(tr *trackedTorrent) (total, downloaded int64, progress float64, complete bool) {
	tr.mu.Lock()
	selection := tr.selection
	tr.mu.Unlock()

	files := tr.t.Files()
	want := wantedFiles(selection, len(files))
	complete = len(want) > 0
	for i, f := range files {
		if !want[i] {
			continue
		}
		total += f.Length()
		done := f.BytesCompleted()
		downloaded += done
		if done < f.Length() {
			complete = false
		}
	}
	if total > 0 {
		progress = float64(downloaded) / float64(total) * 100
	}
	return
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
		log.Print(i18n.T("log.export_fail", short, err))
		return
	}
	log.Print(i18n.T("log.export_ok", short, path))
}

// saveTorrentFile 原子写入种子文件；同名文件已存在且非空时直接复用。
func saveTorrentFile(dir, infoHash string, mi *metainfo.MetaInfo) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", i18n.Errorf("err.save_torrent_dir", err, dir)
	}
	target := filepath.Join(dir, sanitizeFileName(infoHash)+".torrent")
	if st, err := os.Stat(target); err == nil && st.Size() > 0 {
		return target, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", i18n.Errorf("err.check_torrent", err, target)
	}

	tmp := target + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", i18n.Errorf("err.create_tmp_torrent", err, tmp)
	}
	if err := mi.Write(f); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", i18n.Errorf("err.write_torrent", err, tmp)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", i18n.Errorf("err.close_torrent", err, tmp)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", i18n.Errorf("err.save_torrent", err, target)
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
