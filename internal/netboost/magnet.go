// Package netboost 提供磁力链接的「来源增强」能力。
//
// 磁力链接常常只带一个 infohash、不带任何 tracker，此时只能依赖 DHT 找 peer；
// 新设备 / 受限网络里 DHT 路由表为空或 UDP 被限制，就会出现长时间零速度。
// 这里把「补 tracker」做成与下载会话解耦的纯函数：内置清单 + 用户自定义清单，
// 由调用方在加入会话前合并，也支持运行期给已有任务追加。
//
// 扩展方式：改 DefaultTrackers 增删内置项，或让上层传入自定义清单；
// 若以后要改成远程可更新清单，只需替换 AllTrackers 的数据来源。
package netboost

import (
	"net/url"
	"strings"

	"github.com/anacrolix/torrent/metainfo"
)

// DefaultTrackers 是冷启动兜底用的公共 tracker。
// 优先放 HTTP/HTTPS（更容易穿过限制 UDP 的网络），再补 UDP。
// 清单按 2026-11 的 ngosang/trackerslist Best 与公开实测列表刷新，
// 去掉了没有持续维护证据的 HTTPS 地址。增删不影响任何调用方；
// 运行时失效项由 probe + 持久化排除表处理，不必改这里。
var DefaultTrackers = []string{
	"http://tracker.opentrackr.org:1337/announce",
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://explodie.org:6969/announce",
	"https://tracker.nanotor.org:443/announce",
	"http://open.tracker.cl:1337/announce",
	"udp://open.demonii.com:1337/announce",
	"udp://tracker.qu.ax:6969/announce",
	"udp://exodus.desync.com:6969/announce",
}

// ParseTrackers 把用户输入（换行 / 逗号 / 分号 / 空白分隔）解析成合法且去重的
// tracker 列表。非法项直接跳过，设置里的脏数据不会影响下载。
func ParseTrackers(text string) []string {
	out := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	// 按行处理，方便把「从文件导入」的清单写成一行一个并支持 # 注释。
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool {
			return r == '\r' || r == ',' || r == ';' || r == ' ' || r == '\t'
		})
		for _, f := range fields {
			item := strings.TrimSpace(f)
			if !validTracker(item) || seen[trackerKey(item)] {
				continue
			}
			seen[trackerKey(item)] = true
			out = append(out, item)
		}
	}
	return out
}

// Merge 合并多组 tracker，按出现顺序去重。AllTrackers 与运行期补充共用。
func Merge(groups ...[]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, group := range groups {
		for _, item := range group {
			item = strings.TrimSpace(item)
			if item == "" || !validTracker(item) || seen[trackerKey(item)] {
				continue
			}
			seen[trackerKey(item)] = true
			out = append(out, item)
		}
	}
	return out
}

// Boost 把 extra 里尚未出现的 tracker 追加到磁力链接并重新序列化。
// 返回增强后的链接与追加数量；解析失败时原样返回，绝不阻断下载。
// 原链接（含用户可见的完整 magnet）不做持久化改写，增强只发生在加入会话时。
func Boost(raw string, extra []string) (string, int) {
	trimmed := strings.TrimSpace(raw)
	m, err := metainfo.ParseMagnetUri(canonicalMagnet(trimmed))
	if err != nil {
		return raw, 0
	}
	seen := make(map[string]bool, len(m.Trackers))
	for _, tr := range m.Trackers {
		seen[trackerKey(tr)] = true
	}
	added := 0
	for _, tr := range extra {
		tr = strings.TrimSpace(tr)
		if tr == "" || !validTracker(tr) || seen[trackerKey(tr)] {
			continue
		}
		seen[trackerKey(tr)] = true
		m.Trackers = append(m.Trackers, tr)
		added++
	}
	if added == 0 {
		return raw, 0
	}
	return m.String(), added
}

// Count 返回磁力链接自带的 tracker 数量；解析失败返回 0。
func Count(raw string) int {
	m, err := metainfo.ParseMagnetUri(canonicalMagnet(strings.TrimSpace(raw)))
	if err != nil {
		return 0
	}
	return len(m.Trackers)
}

// canonicalMagnet 统一 scheme 与常见参数名的大小写。部分网页会把链接写成
// MAGNET:?XT=...，而 ParseMagnetUri 只认小写 scheme 与小写 xt/tr/dn。
func canonicalMagnet(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "magnet") {
		return raw
	}
	u.Scheme = "magnet"
	q := u.Query()
	norm := make(url.Values, len(q))
	for k, values := range q {
		key := k
		switch strings.ToLower(k) {
		case "xt", "tr", "dn", "x.pe", "as", "xs":
			key = strings.ToLower(k)
		}
		norm[key] = append(norm[key], values...)
	}
	u.RawQuery = norm.Encode()
	return u.String()
}

func validTracker(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "udp", "ws", "wss":
		return true
	}
	return false
}

// trackerKey 用与端口/路径无关的归一化形式判重，避免尾斜杠不同造成重复。
func trackerKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	path := strings.TrimSuffix(u.Path, "/")
	return strings.ToLower(u.Scheme + "://" + u.Host + path)
}
