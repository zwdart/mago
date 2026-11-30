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
