package diagnose

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"mago/internal/i18n"
	"mago/internal/netboost"
)

// 探测用的公共节点。集中放在这里便于以后替换或做成可配置清单。
var (
	dnsHosts   = []string{"tracker.opentrackr.org", "tracker.torrent.eu.org"}
	tcpTargets = []string{
		"tracker.opentrackr.org:1337",
		"tracker.torrent.eu.org:443",
		"tracker.nanotor.org:443",
	}
	udpTargets = []string{
		"router.bittorrent.com:6881",
		"dht.transmissionbt.com:6881",
	}
)

const (
	connectTimeout = 3 * time.Second
	// 最小 DHT ping 报文：d1:ad2:id20:<20 字节>e e1:q4:ping1:t2:mg1:y1:q e
	dhtPing = "d1:ad2:id20:0123456789abcdefghije1:q4:ping1:t2:mg1:y1:qe"
)

// DefaultChecks 返回内置检查项，顺序即报告中的展示顺序。
// 新增检查项：写一个函数、在这里追加、补 doctor.<id>.* 文案即可。
func DefaultChecks() []Check {
	return []Check{
		CheckFunc{Name: "data", Fn: checkDataDir},
		CheckFunc{Name: "listen", Fn: checkListen},
		CheckFunc{Name: "dns", Fn: checkDNS},
		CheckFunc{Name: "tcp", Fn: checkTCP},
		CheckFunc{Name: "udp", Fn: checkUDP},
		CheckFunc{Name: "sources", Fn: checkSources},
		CheckFunc{Name: "trackers", Fn: checkTrackerProbe},
		CheckFunc{Name: "runtime", Fn: checkRuntime},
		CheckFunc{Name: "tasks", Fn: checkTasks},
	}
}

func checkDataDir(_ context.Context, env Env) Result {
	title := i18n.T("doctor.data.title")
	if env.DataDir == "" {
		return Result{Status: StatusFail, Title: title,
			Detail: i18n.T("doctor.data.missing"), Advice: i18n.T("doctor.data.advice")}
	}
	if err := os.MkdirAll(env.DataDir, 0o755); err != nil {
		return Result{Status: StatusFail, Title: title,
			Detail: i18n.T("doctor.data.fail", err), Advice: i18n.T("doctor.data.advice")}
	}
	f, err := os.CreateTemp(env.DataDir, ".mago-doctor-*")
	if err != nil {
		return Result{Status: StatusFail, Title: title,
			Detail: i18n.T("doctor.data.fail", err), Advice: i18n.T("doctor.data.advice")}
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return Result{Status: StatusOK, Title: title,
		Detail:  i18n.T("doctor.data.ok", filepath.Clean(env.DataDir)),
		Metrics: map[string]any{"path": env.DataDir}}
}

func checkListen(ctx context.Context, env Env) Result {
	title := i18n.T("doctor.listen.title")
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return Result{Status: StatusFail, Title: title,
			Detail: i18n.T("doctor.listen.fail", err), Advice: i18n.T("doctor.listen.advice")}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	configured := 0
	if env.Config != nil {
		configured = env.Config.Network.ListenPort
	}
	return Result{Status: StatusOK, Title: title,
		Detail:  i18n.T("doctor.listen.ok", port, configured),
		Advice:  i18n.T("doctor.listen.advice"),
		Metrics: map[string]any{"localPort": port, "listenPort": configured}}
}

func checkDNS(ctx context.Context, _ Env) Result {
	title := i18n.T("doctor.dns.title")
	var lastErr error
	for _, host := range dnsHosts {
		addrs, err := net.DefaultResolver.LookupHost(ctx, host)
		if err == nil && len(addrs) > 0 {
			return Result{Status: StatusOK, Title: title,
				Detail:  i18n.T("doctor.dns.ok", host, len(addrs)),
				Metrics: map[string]any{"host": host, "addresses": len(addrs)}}
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no addresses")
	}
	return Result{Status: StatusWarn, Title: title,
		Detail: i18n.T("doctor.dns.fail", lastErr), Advice: i18n.T("doctor.dns.advice")}
}

func checkTCP(ctx context.Context, _ Env) Result {
	title := i18n.T("doctor.tcp.title")
	var lastErr error
	for _, target := range tcpTargets {
		d := net.Dialer{Timeout: connectTimeout}
		conn, err := d.DialContext(ctx, "tcp", target)
		if err == nil {
			_ = conn.Close()
			return Result{Status: StatusOK, Title: title,
				Detail:  i18n.T("doctor.tcp.ok", target),
				Metrics: map[string]any{"target": target}}
		}
		lastErr = err
	}
	return Result{Status: StatusWarn, Title: title,
		Detail: i18n.T("doctor.tcp.fail", lastErr), Advice: i18n.T("doctor.tcp.advice")}
}

func checkUDP(ctx context.Context, env Env) Result {
	title := i18n.T("doctor.udp.title")
	if env.Config != nil && !env.Config.Network.EnableDHT {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.udp.off"), Advice: i18n.T("doctor.udp.advice")}
	}
	var lastErr error
	for _, target := range udpTargets {
		if err := udpPing(ctx, target); err == nil {
			return Result{Status: StatusOK, Title: title,
				Detail:  i18n.T("doctor.udp.ok", target),
				Metrics: map[string]any{"target": target}}
		} else {
			lastErr = err
		}
	}
	return Result{Status: StatusWarn, Title: title,
		Detail: i18n.T("doctor.udp.fail", lastErr), Advice: i18n.T("doctor.udp.advice")}
}

// udpPing 发一个最小 DHT ping 并等待回包，用来判断 UDP 双向是否被限制。
// 收到任意 UDP 包即视为可达（不校验内容，只判断链路）。
func udpPing(ctx context.Context, target string) error {
	d := net.Dialer{Timeout: connectTimeout}
	conn, err := d.DialContext(ctx, "udp", target)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline := time.Now().Add(connectTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write([]byte(dhtPing)); err != nil {
		return err
	}
	buf := make([]byte, 512)
	_, err = conn.Read(buf)
	return err
}

func checkSources(_ context.Context, env Env) Result {
	title := i18n.T("doctor.sources.title")
	if env.Config == nil {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.sources.unknown"), Advice: i18n.T("doctor.sources.advice")}
	}
	list := env.Config.AllTrackers()
	custom := len(env.Config.Network.ExtraTrackers)
	if len(list) == 0 {
		return Result{Status: StatusWarn, Title: title,
			Detail: i18n.T("doctor.sources.empty"), Advice: i18n.T("doctor.sources.advice")}
	}
	return Result{Status: StatusOK, Title: title,
		Detail:  i18n.T("doctor.sources.ok", len(list), custom),
		Advice:  i18n.T("doctor.sources.advice"),
		Metrics: map[string]any{"total": len(list), "custom": custom}}
}

// checkTrackerProbe 逐项探测生效清单里的 tracker 是否可达，复用 netboost
// 的探测实现；界面「检测并清理」按钮与这里得出的是同一套结论。
// HTTP 只要返回响应就算存活，UDP 走 BEP 15 connect 握手。
func checkTrackerProbe(ctx context.Context, env Env) Result {
	title := i18n.T("doctor.trackers.title")
	if env.Config == nil {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.trackers.unknown")}
	}
	list := env.Config.AllTrackers()
	if len(list) == 0 {
		return Result{Status: StatusWarn, Title: title,
			Detail: i18n.T("doctor.trackers.empty"), Advice: i18n.T("doctor.trackers.advice")}
	}
	opts := netboost.DefaultProbeOptions()
	opts.Timeout = 3 * time.Second
	opts.Parallel = 10
	results := netboost.ProbeAll(ctx, list, opts)
	ok, dead, slow := 0, 0, 0
	for _, r := range results {
		switch r.State {
		case netboost.ProbeOK:
			ok++
		case netboost.ProbeUnreachable:
			dead++
		default:
			slow++
		}
	}
	metrics := map[string]any{
		"total": len(results), "reachable": ok, "dead": dead, "slow": slow,
	}
	if dead == 0 && slow == 0 {
		return Result{Status: StatusOK, Title: title,
			Detail: i18n.T("doctor.trackers.ok", ok), Metrics: metrics}
	}
	return Result{Status: StatusWarn, Title: title,
		Detail:  i18n.T("doctor.trackers.warn", ok, dead, slow),
		Advice:  i18n.T("doctor.trackers.advice"),
		Metrics: metrics}
}

func checkRuntime(_ context.Context, env Env) Result {
	title := i18n.T("doctor.runtime.title")
	if env.Runtime == nil {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.runtime.none"), Advice: i18n.T("doctor.runtime.advice")}
	}
	snap := env.Runtime()
	if snap == nil {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.runtime.none"), Advice: i18n.T("doctor.runtime.advice")}
	}
	metrics := map[string]any{
		"dhtNodes": snap.DHTNodes, "dhtGoodNodes": snap.DHTGoodNodes,
		"torrents": snap.Torrents, "activePeers": snap.ActivePeers,
		"seeders": snap.Seeders, "trackers": snap.Trackers,
	}
	if snap.Torrents > 0 && snap.ActivePeers == 0 {
		return Result{Status: StatusWarn, Title: title,
			Detail:  i18n.T("doctor.runtime.idle", snap.DHTNodes, snap.Torrents),
			Advice:  i18n.T("doctor.runtime.advice"),
			Metrics: metrics}
	}
	return Result{Status: StatusOK, Title: title,
		Detail: i18n.T("doctor.runtime.ok", snap.DHTNodes, snap.DHTGoodNodes,
			snap.Torrents, snap.ActivePeers, snap.Trackers),
		Advice:  i18n.T("doctor.runtime.advice"),
		Metrics: metrics}
}

func checkTasks(_ context.Context, env Env) Result {
	title := i18n.T("doctor.tasks.title")
	if env.Tasks == nil {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.tasks.skipped"), Advice: i18n.T("doctor.tasks.advice")}
	}
	total, failed := env.Tasks()
	if total == 0 {
		return Result{Status: StatusInfo, Title: title,
			Detail: i18n.T("doctor.tasks.none"), Advice: i18n.T("doctor.tasks.advice")}
	}
	if failed > 0 {
		return Result{Status: StatusWarn, Title: title,
			Detail:  i18n.T("doctor.tasks.fail", total, failed),
			Advice:  i18n.T("doctor.tasks.advice"),
			Metrics: map[string]any{"total": total, "failed": failed}}
	}
	return Result{Status: StatusOK, Title: title,
		Detail:  i18n.T("doctor.tasks.ok", total),
		Advice:  i18n.T("doctor.tasks.advice"),
		Metrics: map[string]any{"total": total, "failed": 0}}
}
