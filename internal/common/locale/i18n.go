package locale

import "fmt"

type Context uint8

const (
	defaultContext Context = iota
	Heading
	Short
)

type catalog map[Context]map[string]string

var catalogs = map[Language]catalog{
	SimplifiedChinese: chinese,
}

func (l Language) Text(message string) string {
	if translated, ok := catalogs[l][defaultContext][message]; ok {
		return translated
	}
	return message
}

// TextContext 仅覆盖同一原文在特定语境下的译法。
func (l Language) TextContext(context Context, message string) string {
	if translated, ok := catalogs[l][context][message]; ok {
		return translated
	}
	return l.Text(message)
}

func (l Language) Format(template string, args ...any) string {
	return fmt.Sprintf(l.Text(template), args...)
}

// Startup 用于尚未选定语言时的双语提示。
func Startup(message string) string {
	return SimplifiedChinese.Text(message) + " / " + message
}
