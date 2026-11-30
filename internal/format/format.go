// Package format 提供 CLI 输出用的格式化辅助函数。
package format

import "fmt"

// ShortHash 返回适合表格显示的 infohash 短前缀。
func ShortHash(infohash string) string {
	if len(infohash) > 12 {
		return infohash[:12]
	}
	return infohash
}

// HumanBytes 把字节数格式化为带二进制单位的可读字符串。
func HumanBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	for _, u := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.2f %s", value, u)
		}
	}
	return fmt.Sprintf("%.2f EiB", value/unit)
}

// Truncate 按字节截断字符串，超出部分用省略号表示。
func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
