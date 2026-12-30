package locale

import "testing"

func TestHeadingTranslations(t *testing.T) {
	for _, tc := range []struct{ key, label, heading string }{
		{"Entries", "条目数", "条目"},
		{"Navigation", "移动", "导航"},
		{"Close and quit", "退出", "关闭与退出"},
		{"Search and filters", "搜索与筛选", "搜索与筛选"},
		{"missing", "missing", "missing"},
	} {
		if SimplifiedChinese.Text(tc.key) != tc.label ||
			SimplifiedChinese.TextContext(Heading, tc.key) != tc.heading ||
			English.TextContext(Heading, tc.key) != tc.key {
			t.Errorf("默认或标题译文错误：%q", tc.key)
		}
	}
}

func TestSessionTranslations(t *testing.T) {
	const sample Language = 99
	catalogs[sample] = catalog{
		defaultContext: {"Entries": "Nombre", "%s: %d%%": "%[2]d%% : %[1]s"},
		Heading:        {"Entries": "Éléments"},
	}
	t.Cleanup(func() { delete(catalogs, sample) })
	if sample.TextContext(Short, "Entries") != "Nombre" || sample.TextContext(Heading, "Navigation") != "Navigation" ||
		sample.Format("%s: %d%%", "Entries", 70) != "70% : Entries" {
		t.Fatal("语境回退、参数顺序、百分号或原始数据有误")
	}
	for _, tc := range []struct {
		lang Language
		want string
	}{
		{English, "Entries"}, {SimplifiedChinese, "条目"}, {sample, "Éléments"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			if got := tc.lang.TextContext(Heading, "Entries"); got != tc.want {
				t.Errorf("会话标题 = %q，期望 %q", got, tc.want)
			}
		})
	}
}

func TestStartupLanguageFallback(t *testing.T) {
	if lang, err := Select("fr"); lang != English || err == nil || err.Error() != `不支持的语言 / unsupported language "fr" (zh-CN, en, auto)` {
		t.Fatalf("无效设置：%v, %v", lang, err)
	}
}
