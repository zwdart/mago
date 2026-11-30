package uiapp

import (
	"strings"
	"unicode"
)

// 长文件名的显示采用「保留扩展名的中间省略」：
// 显示为「开头…结尾」，结尾始终包含完整扩展名，避免尾截断把 .mkv / .iso
// 等后缀切掉。这是 macOS Finder、qBittorrent、迅雷等下载工具的通用做法。
//
// 所有 maxWidth 参数以「显示宽度」为单位：ASCII 约 1，中日韩全角字符和
// emoji 约 2。按宽度而不是 rune 数截断，中文名才不会仍然溢出列宽。

const ellipsisChar = "…"

const (
	pickerTypeColWidth = float32(56)
	pickerSizeColWidth = float32(72)
)

// runeWidth 估算单个字符的显示宽度。
func runeWidth(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
		return 0 // 组合符号不占额外宽度
	}
	if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		(r >= 0x3000 && r <= 0x303F) || // CJK 标点
		(r >= 0xFF01 && r <= 0xFF60) || // 全角 ASCII / 假名
		(r >= 0xFFE0 && r <= 0xFFE6) || // 全角符号
		(r >= 0x1F300 && r <= 0x1FAFF) { // emoji
		return 2
	}
	return 1
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

// takeWidth 从左截取显示宽度不超过 maxWidth 的前缀。
func takeWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	w, end := 0, 0
	for i, r := range s {
		rw := runeWidth(r)
		if w+rw > maxWidth {
			break
		}
		w += rw
		end = i + len(string(r))
	}
	return s[:end]
}

// takeWidthRight 从右截取显示宽度不超过 maxWidth 的后缀。
func takeWidthRight(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	rs := []rune(s)
	w, start := 0, len(rs)
	for i := len(rs) - 1; i >= 0; i-- {
		rw := runeWidth(rs[i])
		if w+rw > maxWidth {
			break
		}
		w += rw
		start = i
	}
	return string(rs[start:])
}

// splitFileExt 拆出文件名主体与扩展名（扩展名含前导点）。
// 隐藏文件（.gitignore）、以点结尾、以及明显不合法的长串都不算扩展名；
// 另外识别 .tar.gz 这类复合扩展名，让类型列显示完整后缀。
func splitFileExt(name string) (base, ext string) {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return name, ""
	}
	ext = name[i:]
	if len(ext) > 9 || strings.ContainsAny(ext, "/\\ ") {
		return name, ""
	}
	base = name[:i]
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "gz", "bz2", "xz", "zst":
		if j := strings.LastIndexByte(base, '.'); j > 0 {
			// 前一段为 2~4 个字母（tar / tgz …）时视为复合扩展名
			seg := base[j+1:]
			if len(seg) >= 2 && len(seg) <= 4 && isASCIIAlpha(seg) {
				ext = name[j:]
				base = name[:j]
			}
		}
	}
	return base, ext
}

func isASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return s != ""
}

// elideMiddle 中间省略，用于目录名等无需特意保留后缀的文本。
func elideMiddle(s string, maxWidth int) string {
	if maxWidth < 8 {
		maxWidth = 8
	}
	if displayWidth(s) <= maxWidth {
		return s
	}
	budget := maxWidth - 2 // 为省略号预留 2 个显示宽度
	head := strings.TrimRight(takeWidth(s, budget/2), " ")
	tail := strings.TrimLeft(takeWidthRight(s, budget-budget/2), " ")
	return head + ellipsisChar + tail
}

// elideFileName 保留扩展名的中间省略：结尾一定包含完整扩展名。
// 尾部约占 40% 宽度，因为文件名结尾常含分辨率、集数、版本号等关键信息。
func elideFileName(name string, maxWidth int) string {
	if maxWidth < 12 {
		maxWidth = 12
	}
	if displayWidth(name) <= maxWidth {
		return name
	}
	_, ext := splitFileExt(name)
	if ext == "" {
		return elideMiddle(name, maxWidth)
	}
	budget := maxWidth - 2
	tailBudget := budget * 2 / 5
	if w := displayWidth(ext); w > tailBudget {
		tailBudget = w
	}
	// 头部至少保留 4 个单位，避免出现「…xxx.mkv」这种看不出是什么的截断
	if tailBudget > budget-4 {
		tailBudget = budget - 4
	}
	head := strings.TrimRight(takeWidth(name, budget-tailBudget), " ")
	tail := strings.TrimLeft(takeWidthRight(name, tailBudget), " ")
	return head + ellipsisChar + tail
}

// extLabel 返回「类型」列文本：大写扩展名，无扩展名时为破折号。
func extLabel(name string) string {
	_, ext := splitFileExt(name)
	if ext == "" {
		return "—"
	}
	return strings.ToUpper(strings.TrimPrefix(ext, "."))
}
