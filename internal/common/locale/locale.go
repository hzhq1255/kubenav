package locale

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/kube"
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
		return English, fmt.Errorf("不支持的语言 / unsupported language %q (zh-CN, en, auto)", setting)
	}
}

// WithMessage 保留原始错误链，仅向用户展示指定文案。
func WithMessage(err error, message string) error { return localizedError{err, message} }

type localizedError struct {
	err     error
	message string
}

func (e localizedError) Error() string { return e.message }
func (e localizedError) Unwrap() error { return e.err }

func (l Language) Localize(err error) error {
	if err == nil || l == English {
		return err
	}
	message := err.Error()
	translated := l.Text(message)
	if message == translated {
		translated = l.namespaceErrorText(message)
	}
	if message == translated {
		if cause := errors.Unwrap(err); cause != nil {
			if prefix, ok := strings.CutSuffix(message, ": "+cause.Error()); ok {
				context := l.Text(prefix)
				detail := l.Localize(cause).Error()
				translated = context + ": " + detail
			}
		}
	}
	if translated != message {
		return localizedError{err, translated}
	}
	return err
}

// 命名空间校验错误中的引号由核心生成；提取名称后仅翻译说明。
func (l Language) namespaceErrorText(message string) string {
	value, ok := strings.CutPrefix(message, "namespace ")
	if !ok {
		return message
	}
	for _, suffix := range []string{
		" must be at most 63 characters",
		" must be lowercase alphanumeric or '-', starting and ending alphanumeric",
	} {
		if quoted, ok := strings.CutSuffix(value, suffix); ok {
			if name, err := strconv.Unquote(quoted); err == nil {
				return fmt.Sprintf(l.Text("namespace %q"+suffix), name)
			}
		}
	}
	return message
}

func localeBase(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(locale, "-_.@"); i >= 0 {
		return locale[:i]
	}
	return locale
}

func (l Language) Text(message string) string {
	if l == SimplifiedChinese {
		if translated, ok := zhCN[message]; ok {
			return translated
		}
	}
	return message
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

var probeStatusNames = []string{"not probed", kube.Available, kube.Authentication, kube.Forbidden, kube.TLSError,
	kube.Network, kube.Timeout, kube.Invalid, kube.ExternalAuth, kube.InvalidServiceResponse, kube.UnexpectedServiceStatus,
	kube.Unverified, kube.UnsupportedReview, kube.InvalidReviewResponse, kube.ReviewServerError, kube.UnexpectedReviewStatus}

func (l Language) CanonicalProbeStatus(value string) string {
	if l == SimplifiedChinese {
		// 继续接受改名前的旧中文状态值，避免旧脚本失效。
		if value == "服务可用" {
			return kube.Available
		}
		for _, status := range probeStatusNames {
			if value == l.Text(status) {
				return status
			}
		}
	}
	return value
}

func (l Language) ProbeStatusText(status string) string {
	if l == SimplifiedChinese {
		if text, ok := zhCNProbeStatus[status]; ok {
			return text
		}
	}
	return l.Text(status)
}

// ProbeStatuses 返回筛选器使用的规范状态名。
func ProbeStatuses() []string { return append([]string(nil), probeStatusNames...) }
