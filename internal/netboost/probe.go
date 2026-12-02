package netboost

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 本文件提供 tracker 活性探测与「安全清理」决策，全部是纯函数：
// 不读写配置、不碰界面，UI 与 CLI 诊断共用同一份结果。
//
// 判定口径：
//   - HTTP/HTTPS：只判断服务是否可达。不带参数的 /announce 请求通常返回
//     400，但只要拿到 HTTP 响应就说明 tracker 进程活着，算可用。
//   - UDP：按 BEP 15 发 connect 握手，收到匹配的 connect 响应才算可用。
//   - ws/wss：不做协议实现，标为未检测，绝不参与清理。
//
// 协议判定不是「这个 tracker 是否收录了某个资源」——tracker 只记录向它
// announce 过的 torrent，可达性与具体资源是否有 peer 是两回事。

// ProbeState 是单项探测结论。
type ProbeState string

const (
	ProbeOK          ProbeState = "ok"
	ProbeUnreachable ProbeState = "unreachable"
	ProbeTimeout     ProbeState = "timeout"
	ProbeUnsupported ProbeState = "unsupported"
)

// ProbeResult 是单个 tracker 的探测结果。Detail 是未本地化的技术细节，
// 便于 JSON 消费与问题反馈；界面负责把 State 翻译成中文标记。
type ProbeResult struct {
	Tracker string        `json:"tracker"`
	State   ProbeState    `json:"state"`
	Latency time.Duration `json:"latency_ms"`
	Detail  string        `json:"detail,omitempty"`
}

// ProbeOptions 控制探测节奏。单项超时默认 4 秒，并发默认 8，
// 整个清单通常 4 秒内出结果，不会让界面卡住。
type ProbeOptions struct {
	Timeout  time.Duration
	Parallel int
}

// DefaultProbeOptions 返回界面与诊断共用的默认节奏。
func DefaultProbeOptions() ProbeOptions {
	return ProbeOptions{Timeout: 4 * time.Second, Parallel: 8}
}

// CleanupReason 说明为什么没有执行清理，供界面给出可操作提示。
type CleanupReason string

const (
	CleanupReady       CleanupReason = ""
	CleanupNoDead      CleanupReason = "none"
	CleanupNetworkDown CleanupReason = "network"
	CleanupUDPBlocked  CleanupReason = "udp"
	CleanupTooFew      CleanupReason = "few"
)

// PlanCleanup 决定哪些失效项可以安全停用。宁可不删，也不能因为一次网络
// 抖动把整个来源清单清空：
//   - 只处理「不可达」，超时可能是临时抖动，不动；
//   - HTTP 组全灭 => 判定本机网络整体异常，全不清理；
//   - UDP 全灭但 HTTP 正常 => 判定网络限制 UDP，跳过 UDP 项；
//   - 清理后可用项少于 2 个 => 保留到至少 2 个，避免清空来源。
func PlanCleanup(results []ProbeResult) ([]string, CleanupReason) {
	if len(results) == 0 {
		return nil, CleanupNoDead
	}

	var httpTotal, httpOK, udpTotal, udpOK int
	var dead []string
	for _, r := range results {
		group := probeGroup(r.Tracker)
		switch group {
		case "http":
			httpTotal++
			if r.State == ProbeOK {
				httpOK++
			}
		case "udp":
			udpTotal++
			if r.State == ProbeOK {
				udpOK++
			}
		}
		if r.State == ProbeUnreachable {
			dead = append(dead, r.Tracker)
		}
	}
	if len(dead) == 0 {
		return nil, CleanupNoDead
	}
	if httpTotal > 0 && httpOK == 0 {
		return nil, CleanupNetworkDown
	}
	if udpTotal > 0 && udpOK == 0 && httpOK > 0 {
		var rest []string
		for _, item := range dead {
			if probeGroup(item) != "udp" {
				rest = append(rest, item)
			}
		}
		if len(rest) == 0 {
			return nil, CleanupUDPBlocked
		}
		dead = rest
	}

	// 保留至少两个「不会被停用」的项（可用 / 超时 / 未检测都算还有希望）。
	minKeep := 2
	if len(results)-len(dead) < minKeep {
		keep := minKeep - (len(results) - len(dead))
		if keep >= len(dead) {
			return nil, CleanupTooFew
		}
		dead = dead[:len(dead)-keep]
	}
	if len(dead) == 0 {
		return nil, CleanupTooFew
	}
	return dead, CleanupReady
}

// Normalize 返回 tracker 的归一化标识（忽略大小写与尾斜杠），供上层
// 判断某个地址属于内置清单还是用户自定义清单。
func Normalize(raw string) string { return trackerKey(raw) }

// FilterDisabled 按归一化地址移除已停用的 tracker。内置清单是代码常量，
// 不能真的删掉，所以用持久化排除表在运行时过滤。
func FilterDisabled(list, disabled []string) []string {
	if len(disabled) == 0 {
		return list
	}
	blocked := make(map[string]bool, len(disabled))
	for _, item := range disabled {
		blocked[trackerKey(item)] = true
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if !blocked[trackerKey(item)] {
			out = append(out, item)
		}
	}
	return out
}

// ProbeAll 并发探测整个清单，结果顺序与输入一致。
func ProbeAll(ctx context.Context, list []string, opts ProbeOptions) []ProbeResult {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultProbeOptions().Timeout
	}
	if opts.Parallel <= 0 {
		opts.Parallel = DefaultProbeOptions().Parallel
	}
	results := make([]ProbeResult, len(list))
	sem := make(chan struct{}, opts.Parallel)
	var wg sync.WaitGroup
	for i, item := range list {
		wg.Add(1)
		go func(idx int, raw string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
			defer cancel()
			results[idx] = Probe(probeCtx, raw)
		}(i, item)
	}
	wg.Wait()
	return results
}

// Probe 探测单个 tracker 是否可达。
func Probe(ctx context.Context, raw string) ProbeResult {
	start := time.Now()
	res := ProbeResult{Tracker: raw}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		res.State, res.Detail = ProbeUnreachable, "invalid tracker URL"
		return res
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		res = probeHTTP(ctx, u)
	case "udp":
		res = probeUDP(ctx, u)
	default:
		res.State = ProbeUnsupported
		res.Detail = "protocol not probed: " + u.Scheme
	}
	res.Tracker = raw
	res.Latency = time.Since(start)
	return res
}

func probeHTTP(ctx context.Context, u *url.URL) ProbeResult {
	client := &http.Client{
		Timeout: 0, // 由 ctx 统一控制
		// 探测的是本机到 tracker 的直连能力，走系统代理会把「代理可用」
		// 误判成「tracker 可用」，也会让 UDP 与 HTTP 的判定口径不一致。
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return ProbeResult{State: ProbeUnreachable, Detail: err.Error()}
	}
	req.Header.Set("User-Agent", "mago-tracker-probe/1")
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{State: probeErrorState(err), Detail: err.Error()}
	}
	defer resp.Body.Close()
	// 拿到任意 HTTP 响应即视为服务存活：不带 infohash 的 announce 请求
	// 返回 400 / 404 都是 tracker 的正常行为。
	return ProbeResult{State: ProbeOK, Detail: fmt.Sprintf("HTTP %d", resp.StatusCode)}
}

// udpProtocolID 是 BEP 15 的 magic constant 0x41727101980。
const udpProtocolID uint64 = 0x41727101980

func probeUDP(ctx context.Context, u *url.URL) ProbeResult {
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "80")
	}
	deadline := time.Now().Add(4 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn, err := net.DialTimeout("udp", addr, time.Until(deadline))
	if err != nil {
		return ProbeResult{State: probeErrorState(err), Detail: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)

	var txID [4]byte
	_, _ = rand.Read(txID[:])
	req := make([]byte, 16)
	binary.BigEndian.PutUint64(req[0:8], udpProtocolID)
	binary.BigEndian.PutUint32(req[8:12], 0) // action: connect
	copy(req[12:16], txID[:])
	if _, err := conn.Write(req); err != nil {
		return ProbeResult{State: probeErrorState(err), Detail: err.Error()}
	}

	type reply struct {
		state  ProbeState
		detail string
	}
	ch := make(chan reply, 1)
	go func() {
		buf := make([]byte, 64)
		n, err := conn.Read(buf)
		if err != nil {
			ch <- reply{probeErrorState(err), err.Error()}
			return
		}
		if n < 16 || binary.BigEndian.Uint32(buf[0:4]) != 0 ||
			binary.BigEndian.Uint32(buf[4:8]) != binary.BigEndian.Uint32(txID[:]) {
			ch <- reply{ProbeUnreachable, "invalid connect reply"}
			return
		}
		ch <- reply{ProbeOK, "BEP15 connect ok"}
	}()
	select {
	case <-ctx.Done():
		return ProbeResult{State: ProbeTimeout, Detail: "context cancelled"}
	case r := <-ch:
		return ProbeResult{State: r.state, Detail: r.detail}
	}
}

func probeErrorState(err error) ProbeState {
	if errors.Is(err, context.DeadlineExceeded) {
		return ProbeTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ProbeTimeout
	}
	return ProbeUnreachable
}

func probeGroup(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "other"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return "http"
	case "udp":
		return "udp"
	default:
		return "other"
	}
}
