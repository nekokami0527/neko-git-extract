package utils

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var verboseEnabled = false

func SetVerbose(enabled bool) {
    verboseEnabled = enabled
}

func ExtractDomain(inputURL string) string {
	u, err := url.Parse(inputURL)
	if err != nil {
		return "unknown"
	}

	domain := u.Hostname()
	// 替换特殊字符
	domain = strings.ReplaceAll(domain, ".", "_")
	domain = strings.ReplaceAll(domain, ":", "_")

	return domain
}

func LogError(format string, args ...interface{}) {
	fmt.Printf("[ERROR] "+format+"\n", args...)
}

func LogInfo(format string, args ...interface{}) {
	fmt.Printf("[INFO] "+format+"\n", args...)
}

func LogSuccess(format string, args ...interface{}) {
	fmt.Printf("[SUCCESS] "+format+"\n", args...)
}

func LogDebug(format string, args ...interface{}) {
    if verboseEnabled {
        fmt.Printf("[DEBUG] "+format+"\n", args...)
    }
}

// 从 objects/info/packs 内容中提取 pack 的哈希值
// 典型内容形如："P pack-<hash>.pack"
func ExtractPackHashes(content string) []string {
	re := regexp.MustCompile(`pack-([0-9a-fA-F]{40})\.pack`)
	var hashes []string
	for _, m := range re.FindAllStringSubmatch(content, -1) {
		if len(m) >= 2 {
			hashes = append(hashes, strings.ToLower(m[1]))
		}
	}
	return hashes
}
