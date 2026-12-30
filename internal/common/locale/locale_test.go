package locale

import "testing"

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
