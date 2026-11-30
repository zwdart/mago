package uiapp

import (
	"strings"
	"testing"
)

const (
	testHashA = "0123456789abcdef0123456789abcdef01234567"
	testHashB = "fedcba9876543210fedcba9876543210fedcba98"
)

func TestExtractMagnetPlain(t *testing.T) {
	raw := "magnet:?xt=urn:btih:" + testHashA + "&dn=Some%20Movie%202026"
	got, ok := extractMagnet(raw)
	if !ok {
		t.Fatal("未识别纯磁力链接")
	}
	if got.magnet != raw {
		t.Fatalf("链接被改写: %q", got.magnet)
	}
	if got.name != "Some Movie 2026" {
		t.Fatalf("dn 未正确解码: %q", got.name)
	}
}

func TestExtractMagnetEmbeddedInText(t *testing.T) {
	text := "看看这个资源  magnet:?xt=urn:btih:" + testHashA + "&dn=Demo  很好用"
	got, ok := extractMagnet(text)
	if !ok {
		t.Fatal("文本中的磁力链接未识别")
	}
	if strings.Contains(got.magnet, "很好用") || strings.Contains(got.magnet, "看看") {
		t.Fatalf("把中文一起吞进链接: %q", got.magnet)
	}
	if !strings.HasPrefix(got.magnet, "magnet:?xt=urn:btih:"+testHashA) {
		t.Fatalf("链接不完整: %q", got.magnet)
	}
}

func TestExtractMagnetFirstOfMany(t *testing.T) {
	text := "magnet:?xt=urn:btih:" + testHashA + "&dn=first\nmagnet:?xt=urn:btih:" + testHashB + "&dn=second"
	got, ok := extractMagnet(text)
	if !ok {
		t.Fatal("多链接未识别")
	}
	if !strings.Contains(got.magnet, testHashA) {
		t.Fatalf("没有取第一个链接: %q", got.magnet)
	}
}

func TestExtractMagnetUppercaseScheme(t *testing.T) {
	got, ok := extractMagnet("MAGNET:?xt=urn:btih:" + testHashA)
	if !ok {
		t.Fatal("大写 scheme 未识别")
	}
	if !strings.HasPrefix(got.magnet, "magnet:?") {
		t.Fatalf("scheme 未规范化为小写: %q", got.magnet)
	}
}

func TestExtractMagnetWithoutDisplayName(t *testing.T) {
	got, ok := extractMagnet("magnet:?xt=urn:btih:" + testHashA)
	if !ok {
		t.Fatal("无 dn 的链接未识别")
	}
	if got.name == "" || got.name == testHashA {
		t.Fatalf("无 dn 时应显示短哈希: %q", got.name)
	}
}

func TestExtractMagnetRejectsInvalid(t *testing.T) {
	for _, text := range []string{
		"",
		"这是一个普通链接 https://example.com/file.torrent",
		"magnet:?dn=no-infohash",
		"magnet:?xt=urn:btih:nothex",
	} {
		if got, ok := extractMagnet(text); ok {
			t.Errorf("无效文本被识别为磁力: %q -> %+v", text, got)
		}
	}
}

func TestExtractMagnetTrailingPunctuation(t *testing.T) {
	got, ok := extractMagnet("详见 magnet:?xt=urn:btih:" + testHashA + "。")
	if !ok {
		t.Fatal("带中文句号的链接未识别")
	}
	if strings.HasSuffix(got.magnet, "。") {
		t.Fatalf("尾部标点未去掉: %q", got.magnet)
	}
}
