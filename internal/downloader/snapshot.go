package downloader

import (
	"reflect"
	"strings"
)

// NetSnapshot 是一次下载会话的网络快照，供诊断框架与界面展示使用。
// 字段刻意只放原始数值，不掺任何本地化文案，方便 JSON 序列化与后续扩展。
type NetSnapshot struct {
	ListenPort   int `json:"listenPort"`
	DHTServers   int `json:"dhtServers"`
	DHTNodes     int `json:"dhtNodes"`
	DHTGoodNodes int `json:"dhtGoodNodes"`
	Torrents     int `json:"torrents"`
	TotalPeers   int `json:"totalPeers"`
	ActivePeers  int `json:"activePeers"`
	Seeders      int `json:"seeders"`
	Trackers     int `json:"trackers"`
}

// Snapshot 汇总当前会话状态。没有运行中的会话时返回零值而不是错误，
// 让 CLI 的 mago doctor 也能独立运行。
func (s *Session) Snapshot() NetSnapshot {
	out := NetSnapshot{}
	if s.client == nil {
		return out
	}
	out.ListenPort = s.client.LocalPort()
	for _, ds := range s.client.DhtServers() {
		if ds == nil {
			continue
		}
		out.DHTServers++
		nodes, good := dhtNodeCounts(ds.Stats())
		out.DHTNodes += nodes
		out.DHTGoodNodes += good
	}

	s.mu.Lock()
	running := append([]*trackedTorrent(nil), s.running...)
	s.mu.Unlock()
	out.Torrents = len(running)
	for _, tr := range running {
		if tr.t == nil {
			continue
		}
		st := tr.t.Stats()
		out.TotalPeers += st.TotalPeers
		out.ActivePeers += st.ActivePeers
		out.Seeders += st.ConnectedSeeders
		tr.mu.Lock()
		out.Trackers += tr.trackers
		tr.mu.Unlock()
	}
	return out
}

// dhtNodeCounts 从 DhtServer.Stats() 的 interface{} 里读出节点数。
// 用反射做适配，避免把 dht/v2 的具体类型泄漏到诊断框架。
func dhtNodeCounts(v any) (nodes, good int) {
	if v == nil {
		return 0, 0
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return 0, 0
	}
	if f := rv.FieldByName("Nodes"); f.IsValid() && f.CanInt() {
		nodes = int(f.Int())
	}
	if f := rv.FieldByName("GoodNodes"); f.IsValid() && f.CanInt() {
		good = int(f.Int())
	}
	return
}

// trackerFingerprint 用清单内容生成指纹，避免同一份清单被重复追加。
func trackerFingerprint(list []string) string {
	return strings.Join(list, "|")
}
