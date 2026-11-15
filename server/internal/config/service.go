package config

import "strings"

// MaskPAT 脱敏：保留前3后3，中间 ***；长度<=8 全部 *。
func MaskPAT(pat string) string {
	n := len(pat)
	if n == 0 {
		return ""
	}
	if n <= 8 {
		return strings.Repeat("*", n)
	}
	return pat[:3] + "***" + pat[n-3:]
}

// BrowseURL 计算 issue 浏览前缀：优先 override，否则 base + /browse。
func BrowseURL(base, override string) string {
	if override != "" {
		return strings.TrimRight(override, "/")
	}
	return strings.TrimRight(base, "/") + "/browse"
}
