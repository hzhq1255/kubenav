package terminal

import (
	"fmt"

	"github.com/hzhq1255/kubenav/internal/presentation"
)

// 补全允许尾随参数，但只有不带参数时绕过语言偏好。
func (a app) completeCommand(_ []string) error {
	entries, err := a.directory.Entries()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		fmt.Fprintf(a.out, "%s\n%s\n", entry.ID, presentation.Display(entry.Name))
	}
	return nil
}
