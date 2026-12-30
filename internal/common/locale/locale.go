package locale

import (
	"fmt"
	"os"
	"strings"
)

type Language uint8

const (
	English Language = iota
	SimplifiedChinese
)

// auto 从终端环境判断语言，按 LC_ALL、LC_MESSAGES、LANG 的顺序取值。
func Select(setting string) (Language, error) {
	if strings.EqualFold(strings.TrimSpace(setting), "auto") {
		for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
			if value := os.Getenv(key); value != "" {
				if localeBase(value) == "zh" {
					return SimplifiedChinese, nil
				}
				break
			}
		}
		return English, nil
	}
	switch localeBase(setting) {
	case "zh":
		return SimplifiedChinese, nil
	case "en":
		return English, nil
	default:
		return English, fmt.Errorf("%s %q (zh-CN, en, auto)", Startup("unsupported language"), setting)
	}
}

func localeBase(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(locale, "-_.@"); i >= 0 {
		return locale[:i]
	}
	return locale
}

func (l Language) Dependencies(values []string) string {
	if l == English {
		return strings.Join(values, ", ")
	}
	labels := make([]string, 0, len(values))
	for _, value := range values {
		labels = append(labels, l.Text(value))
	}
	return strings.Join(labels, "、")
}
