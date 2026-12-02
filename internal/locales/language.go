package locales

import "strings"

// Preferred returns the supported language tag that best matches tag.
func Preferred(tag string) string {
	if strings.HasPrefix(tag, "zh") || tag == "" {
		return "zh-Hans"
	}
	return "en"
}
