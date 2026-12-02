package netboost

import (
	"strings"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
)

const sampleMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=sample"

func TestParseTrackers(t *testing.T) {
	in := "https://a.example/announce, udp://b.example:80/announce\n" +
		"https://a.example/announce/ ; not-a-url\n\nftp://c.example/x"
	got := ParseTrackers(in)
	want := []string{"https://a.example/announce", "udp://b.example:80/announce"}
	if len(got) != len(want) {
		t.Fatalf("期望 %d 项，得到 %+v", len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 项 = %q，期望 %q", i, got[i], want[i])
		}
	}
}

func TestMergeKeepsOrderAndDedups(t *testing.T) {
	got := Merge(
		[]string{"udp://a.example:80/announce", "https://b.example/announce"},
		[]string{"https://b.example/announce/", "udp://c.example:6969/announce"},
	)
	if len(got) != 3 {
		t.Fatalf("合并后应剩 3 项（含尾斜杠去重），得到 %+v", got)
	}
	if got[0] != "udp://a.example:80/announce" || got[2] != "udp://c.example:6969/announce" {
		t.Fatalf("顺序应保持首次出现顺序: %+v", got)
	}
}

func TestBoostAddsMissingTrackersOnce(t *testing.T) {
	withOne := sampleMagnet + "&tr=" + urlEscape("udp://keep.example:80/announce")
	extra := []string{
		"udp://keep.example:80/announce/",
		"https://new.example/announce",
		"https://new.example/announce",
	}
	boosted, added := Boost(withOne, extra)
	if added != 1 {
		t.Fatalf("应只追加 1 个新 tracker，得到 %d", added)
	}
	m, err := metainfo.ParseMagnetUri(boosted)
	if err != nil {
		t.Fatalf("增强后的链接无法解析: %v (%s)", err, boosted)
	}
	if len(m.Trackers) != 2 {
		t.Fatalf("应保留原有 tracker 并追加 1 个，得到 %+v", m.Trackers)
	}
	if m.InfoHash.HexString() != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatal("infohash 被意外改动")
	}
	if _, again := Boost(boosted, extra); again != 0 {
		t.Fatalf("再次 Boost 不应追加，得到 %d", again)
	}
}

func TestBoostLeavesBrokenMagnetUntouched(t *testing.T) {
	raw := "not-a-magnet"
	got, added := Boost(raw, DefaultTrackers)
	if got != raw || added != 0 {
		t.Fatalf("非法链接应原样返回，得到 %q / %d", got, added)
	}
}

func TestBoostNormalizesUppercaseMagnet(t *testing.T) {
	raw := "MAGNET:?XT=urn:btih:0123456789abcdef0123456789abcdef01234567&DN=sample"
	boosted, added := Boost(raw, []string{"https://new.example/announce"})
	if added != 1 {
		t.Fatalf("大写 scheme/参数也应能解析并追加，得到 %d", added)
	}
	if !strings.HasPrefix(boosted, "magnet:?xt=") {
		t.Fatalf("输出应为标准小写 scheme，得到 %s", boosted)
	}
	if Count(boosted) != 1 {
		t.Fatal("Count 未统计到追加的 tracker")
	}
	if Count(raw) != 0 {
		t.Fatal("原始链接没有 tracker，Count 应为 0")
	}
}

func urlEscape(s string) string {
	// tracker 地址在真实链接里会被 url-encode；这里用标准库保持一致。
	return strings.ReplaceAll(strings.ReplaceAll(s, ":", "%3A"), "/", "%2F")
}
