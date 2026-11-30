package downloader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

func testMetaInfo(t *testing.T) (metainfo.MetaInfo, string) {
	t.Helper()
	infoBytes, err := bencode.Marshal(&metainfo.Info{
		PieceLength: 16384,
		Name:        "smoke-test",
		Length:      42,
	})
	if err != nil {
		t.Fatal(err)
	}
	mi := metainfo.MetaInfo{
		InfoBytes: infoBytes,
		Announce:  "udp://tracker.example:6969/announce",
	}
	return mi, metainfo.HashBytes(infoBytes).HexString()
}

func TestSaveTorrentFileWritesValidTorrent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "torrents")
	mi, infoHash := testMetaInfo(t)

	path, err := saveTorrentFile(dir, infoHash, &mi)
	if err != nil {
		t.Fatalf("导出种子文件失败: %v", err)
	}
	want := filepath.Join(dir, infoHash+".torrent")
	if path != want {
		t.Fatalf("路径错误: 得到 %s，期望 %s", path, want)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("临时文件不应残留: %v", err)
	}

	loaded, err := metainfo.LoadFromFile(path)
	if err != nil {
		t.Fatalf("导出的文件不是合法种子文件: %v", err)
	}
	if got := loaded.HashInfoBytes().HexString(); got != infoHash {
		t.Fatalf("infohash 不一致: 得到 %s，期望 %s", got, infoHash)
	}
	if loaded.Announce != mi.Announce {
		t.Fatalf("tracker 不一致: 得到 %s，期望 %s", loaded.Announce, mi.Announce)
	}
}

func TestSaveTorrentFileReusesExisting(t *testing.T) {
	dir := t.TempDir()
	mi, infoHash := testMetaInfo(t)
	path, err := saveTorrentFile(dir, infoHash, &mi)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := saveTorrentFile(dir, infoHash, &mi); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("已存在的种子文件不应被覆盖，得到 %q", got)
	}
}

func TestSanitizeFileName(t *testing.T) {
	got := sanitizeFileName("../abc123?name")
	if strings.ContainsAny(got, `/\?:*"<>|`) {
		t.Fatalf("文件名仍含非法字符: %q", got)
	}
	if got != sanitizeFileName(filepath.Base(got)) {
		t.Fatalf("文件名可能被解析为路径: %q", got)
	}
}

func TestSelectionRoundTrip(t *testing.T) {
	raw := encodeSelection([]int{3, 1, 1, 9})
	if raw != "[1,3,9]" {
		t.Fatalf("选择应排序去重后序列化: %s", raw)
	}
	got := decodeSelection(raw)
	if len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 9 {
		t.Fatalf("反序列化错误: %v", got)
	}

	all := wantedFiles("", 4)
	if len(all) != 4 || !all[0] || !all[3] {
		t.Fatalf("空选择应表示全部文件: %v", all)
	}
	part := wantedFiles(raw, 4)
	if len(part) != 2 || !part[1] || !part[3] || part[2] {
		t.Fatalf("越界下标应被忽略: %v", part)
	}
}
