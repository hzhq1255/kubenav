package locale

import (
	"errors"
	"testing"
)

func TestTranslationPreservesCauseAndStatusNames(t *testing.T) {
	cause := errors.New("private detail")
	err := SimplifiedChinese.Localize(WithMessage(cause, "cannot probe this target"))
	if !errors.Is(err, cause) || err.Error() != SimplifiedChinese.Text("cannot probe this target") {
		t.Fatal("翻译必须保留错误身份并隐藏底层详情")
	}
	statuses := ProbeStatuses()
	first := statuses[0]
	statuses[0] = "changed"
	if ProbeStatuses()[0] != first {
		t.Fatal("修改筛选候选不应改变其他界面的状态名")
	}
}

func TestLanguageSelection(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
	assertLanguage := func(setting string, want Language) {
		t.Helper()
		got, err := Select(setting)
		if err != nil || got != want {
			t.Fatalf("Select(%q) = %v, %v; want %v", setting, got, err, want)
		}
	}

	assertLanguage("en", English)
	assertLanguage("auto", English)
	t.Setenv("LC_MESSAGES", "zh_CN.UTF-8")
	assertLanguage("auto", SimplifiedChinese)
	t.Setenv("LC_ALL", "en_GB.UTF-8")
	assertLanguage("auto", English)
	assertLanguage("zh-CN", SimplifiedChinese)
	if _, err := Select("fr"); err == nil {
		t.Fatal("unsupported explicit language should give an error")
	}
}
