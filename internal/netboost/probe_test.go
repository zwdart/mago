package netboost

import (
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProbeHTTPResponseMeansAlive(t *testing.T) {
	// tracker 对不带 infohash 的 announce 请求通常返回 400，仍应判为存活。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	r := Probe(context.Background(), srv.URL+"/announce")
	if r.State != ProbeOK {
		t.Fatalf("拿到 HTTP 响应应判为可用，得到 %s / %s", r.State, r.Detail)
	}
	if r.Tracker != srv.URL+"/announce" || r.Latency <= 0 {
		t.Fatalf("结果字段不完整: %+v", r)
	}
}

func TestProbeHTTPRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r := Probe(ctx, "http://"+addr+"/announce")
	if r.State != ProbeUnreachable {
		t.Fatalf("连接被拒应判为失效，得到 %s / %s", r.State, r.Detail)
	}
}

func TestProbeUDPConnectHandshake(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() {
		buf := make([]byte, 64)
		n, from, err := conn.ReadFrom(buf)
		if err != nil || n < 16 {
			return
		}
		reply := make([]byte, 16)
		binary.BigEndian.PutUint32(reply[0:4], 0) // action: connect
		copy(reply[4:8], buf[12:16])              // 回显 transaction id
		binary.BigEndian.PutUint64(reply[8:16], 0x1234567890)
		_, _ = conn.WriteTo(reply, from)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := Probe(ctx, "udp://"+conn.LocalAddr().String()+"/announce")
	if r.State != ProbeOK {
		t.Fatalf("合法的 BEP15 connect 响应应判为可用，得到 %s / %s", r.State, r.Detail)
	}
}

func TestProbeUnsupportedNeverCleaned(t *testing.T) {
	r := Probe(context.Background(), "wss://example.com/announce")
	if r.State != ProbeUnsupported {
		t.Fatalf("未实现协议应标为未检测，得到 %s", r.State)
	}
}

func TestProbeAllKeepsInputOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()
	list := []string{srv.URL + "/a", "wss://example.com/x", srv.URL + "/b"}
	got := ProbeAll(context.Background(), list, ProbeOptions{Timeout: 2 * time.Second, Parallel: 2})
	if len(got) != len(list) {
		t.Fatalf("结果数量不符: %d", len(got))
	}
	for i := range list {
		if got[i].Tracker != list[i] {
			t.Fatalf("第 %d 项顺序错乱: %s", i, got[i].Tracker)
		}
	}
	if got[0].State != ProbeOK || got[1].State != ProbeUnsupported || got[2].State != ProbeOK {
		t.Fatalf("并发探测结果错误: %+v", got)
	}
}

func TestPlanCleanupProtections(t *testing.T) {
	ok := func(s string) ProbeResult {
		return ProbeResult{Tracker: s, State: ProbeOK}
	}
	dead := func(s string) ProbeResult {
		return ProbeResult{Tracker: s, State: ProbeUnreachable}
	}
	timeout := func(s string) ProbeResult {
		return ProbeResult{Tracker: s, State: ProbeTimeout}
	}

	t.Run("removes only unreachable", func(t *testing.T) {
		in := []ProbeResult{
			ok("https://a.example/announce"), ok("https://b.example/announce"),
			dead("https://c.example/announce"), timeout("https://d.example/announce"),
		}
		got, reason := PlanCleanup(in)
		if reason != CleanupReady || len(got) != 1 || got[0] != "https://c.example/announce" {
			t.Fatalf("应只清理 1 个失效项，得到 %+v / %s", got, reason)
		}
	})

	t.Run("network down keeps everything", func(t *testing.T) {
		in := []ProbeResult{dead("https://a.example/announce"), dead("https://b.example/announce")}
		got, reason := PlanCleanup(in)
		if reason != CleanupNetworkDown || len(got) != 0 {
			t.Fatalf("HTTP 全灭时不应清理，得到 %+v / %s", got, reason)
		}
	})

	t.Run("udp blocked is not misread as dead trackers", func(t *testing.T) {
		in := []ProbeResult{
			ok("https://a.example/announce"), ok("https://b.example/announce"),
			dead("udp://u1.example:80/announce"), dead("udp://u2.example:6969/announce"),
		}
		got, reason := PlanCleanup(in)
		if reason != CleanupUDPBlocked || len(got) != 0 {
			t.Fatalf("UDP 全灭但 HTTP 正常时应跳过清理，得到 %+v / %s", got, reason)
		}
	})

	t.Run("keeps at least two sources", func(t *testing.T) {
		in := []ProbeResult{
			ok("https://a.example/announce"),
			dead("https://b.example/announce"),
		}
		got, reason := PlanCleanup(in)
		if reason != CleanupTooFew || len(got) != 0 {
			t.Fatalf("只剩 1 个可用项时不应清理，得到 %+v / %s", got, reason)
		}
	})

	t.Run("trims cleanup so two sources remain", func(t *testing.T) {
		in := []ProbeResult{
			ok("https://a.example/announce"),
			dead("https://b.example/announce"), dead("https://c.example/announce"),
		}
		got, reason := PlanCleanup(in)
		if reason != CleanupReady || len(got) != 1 {
			t.Fatalf("应只清理到剩 2 个来源，得到 %+v / %s", got, reason)
		}
	})

	t.Run("no dead entries", func(t *testing.T) {
		got, reason := PlanCleanup([]ProbeResult{ok("https://a.example/announce")})
		if reason != CleanupNoDead || len(got) != 0 {
			t.Fatalf("没有失效项应直接返回，得到 %+v / %s", got, reason)
		}
	})
}

func TestFilterDisabledNormalizes(t *testing.T) {
	list := []string{
		"https://a.example/announce",
		"udp://b.example:80/announce",
		"https://c.example/announce",
	}
	got := FilterDisabled(list, []string{"https://a.example/announce/", "UDP://B.EXAMPLE:80/announce"})
	if len(got) != 1 || got[0] != "https://c.example/announce" {
		t.Fatalf("归一化排除失败: %+v", got)
	}
	if out := FilterDisabled(list, nil); len(out) != len(list) {
		t.Fatal("空排除表不应改变清单")
	}
}
