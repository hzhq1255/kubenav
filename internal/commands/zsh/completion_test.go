package zsh

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestCompletionKeepsIDAndNamePairs(t *testing.T) {
	var out bytes.Buffer
	err := Complete(&out, func() ([]model.Entry, error) {
		return []model.Entry{{ID: "b", Name: "生产\n环境"}, {ID: "a", Name: "two words"}}, nil
	})
	if err != nil || out.String() != "b\n生产�环境\na\ntwo words\n" {
		t.Fatalf("补全应按原顺序为每项输出两行：%v %q", err, out.String())
	}
}

func TestCompletionRejectsPartialResults(t *testing.T) {
	failed := errors.New("failed")
	var out bytes.Buffer
	err := Complete(&out, func() ([]model.Entry, error) {
		return []model.Entry{{ID: "partial"}}, failed
	})
	if !errors.Is(err, failed) || out.Len() != 0 {
		t.Fatalf("读取失败仍输出补全：%v %q", err, out.String())
	}
}
