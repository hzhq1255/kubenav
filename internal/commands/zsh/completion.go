package zsh

import (
	"fmt"
	"io"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// 补全允许尾随参数，但只有不带参数时绕过语言偏好。
func Complete(out io.Writer, list func() ([]model.Entry, error)) error {
	entries, err := list()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		fmt.Fprintf(out, "%s\n%s\n", entry.ID, presentation.Display(entry.Name))
	}
	return nil
}
