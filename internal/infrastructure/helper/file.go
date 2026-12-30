package helper

import "fmt"

// FormatFileSize 将字节数转为可读文件大小字符串
// 例如: 0 -> "0 B", 1024 -> "1.00 KB", 2594100472 -> "2.42 GB"
func FormatFileSize(bytes int64) (size float64, unit string) {
	if bytes <= 0 {
		return 0, "B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	size = float64(bytes)
	unitIdx := 0
	for size >= 1024 && unitIdx < len(units)-1 {
		size /= 1024
		unitIdx++
	}
	if unitIdx == 0 {
		return size, "B"
	}
	return size, units[unitIdx]
}

func FileSize(bytes int64) (str string) {
	size, unit := FormatFileSize(bytes)
	return fmt.Sprintf("%.2f %s", size, unit)
}
