package uiapp

import (
	"strings"
	"testing"
)

func TestElideFileNameKeepsExtension(t *testing.T) {
	long := "[Group] A.Very.Long.Movie.Title.2026.2160p.HDR10.x265.10bit.DDP5.1.Atmos.mkv"
	got := elideFileName(long, 48)
	if !strings.HasSuffix(got, ".mkv") {
		t.Fatalf("扩展名被截掉: %q", got)
	}
	if !strings.Contains(got, ellipsisChar) {
		t.Fatalf("未做中间省略: %q", got)
	}
	if !strings.HasPrefix(got, "[Group]") {
		t.Fatalf("未保留开头: %q", got)
	}
	if w := displayWidth(got); w > 48 {
		t.Fatalf("超出显示宽度: %d > 48, %q", w, got)
	}
}

func TestElideFileNameShortUnchanged(t *testing.T) {
	for _, s := range []string{"movie.mkv", "README", "中文电影.mp4", ".gitignore"} {
		if got := elideFileName(s, 48); got != s {
			t.Fatalf("短名被改写: %q -> %q", s, got)
		}
	}
}

func TestElideFileNameWideChars(t *testing.T) {
	long := "这是一部名字特别特别特别长的中文高清电影完整收藏版本无删减.mkv"
	got := elideFileName(long, 30)
	if !strings.HasSuffix(got, ".mkv") {
		t.Fatalf("中文名扩展名被截掉: %q", got)
	}
	if w := displayWidth(got); w > 30 {
		t.Fatalf("中文名超出显示宽度: %d > 30, %q", w, got)
	}
}

func TestElideFileNameNoExtension(t *testing.T) {
	long := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	got := elideFileName(long, 20)
	if strings.Contains(got, ".") {
		t.Fatalf("无后缀文件名出现多余点: %q", got)
	}
	if w := displayWidth(got); w > 20 {
		t.Fatalf("超出显示宽度: %d > 20, %q", w, got)
	}
	if !strings.HasPrefix(got, "abcdef") || !strings.HasSuffix(got, "XYZ") {
		t.Fatalf("中间省略未同时保留头尾: %q", got)
	}
}

func TestSplitFileExt(t *testing.T) {
	cases := []struct {
		name, base, ext string
	}{
		{"movie.mkv", "movie", ".mkv"},
		{"a.b.c", "a.b", ".c"},
		{".gitignore", ".gitignore", ""},
		{"noext", "noext", ""},
		{"trailing.", "trailing.", ""},
		{"archive.tar.gz", "archive", ".tar.gz"},
		{"data.1.gz", "data.1", ".gz"},
		{"a.reallylongnotanext", "a.reallylongnotanext", ""},
	}
	for _, c := range cases {
		base, ext := splitFileExt(c.name)
		if base != c.base || ext != c.ext {
			t.Errorf("splitFileExt(%q) = (%q, %q), want (%q, %q)", c.name, base, ext, c.base, c.ext)
		}
	}
}

func TestExtLabel(t *testing.T) {
	cases := []struct{ name, want string }{
		{"movie.mkv", "MKV"},
		{"archive.tar.gz", "TAR.GZ"},
		{"README", "—"},
		{".gitignore", "—"},
	}
	for _, c := range cases {
		if got := extLabel(c.name); got != c.want {
			t.Errorf("extLabel(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestElideMiddle(t *testing.T) {
	long := "SomeVeryLongDirectoryNameThatDoesNotFitInTheList"
	got := elideMiddle(long, 24)
	if w := displayWidth(got); w > 24 {
		t.Fatalf("超出显示宽度: %d > 24, %q", w, got)
	}
	if !strings.HasPrefix(got, "Some") || !strings.HasSuffix(got, "List") {
		t.Fatalf("中间省略未同时保留头尾: %q", got)
	}
	if got := elideMiddle("short", 24); got != "short" {
		t.Fatalf("短文本被改写: %q", got)
	}
}
