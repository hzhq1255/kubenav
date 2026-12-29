package console

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type partialAnswer struct{ err error }

func (r partialAnswer) Read(p []byte) (int, error) { return copy(p, "yes"), r.err }

func TestConfirmRejectsIncompletePromptOrAnswer(t *testing.T) {
	failure := errors.New("stream failed")
	for _, failAt := range []int{1, 2} {
		writes := 0
		writer := pathTestWriter(func(p []byte) (int, error) {
			writes++
			if writes == failAt {
				return 0, failure
			}
			return len(p), nil
		})
		in := strings.NewReader("yes\n")
		c := Console{In: bufio.NewReader(in), Out: tableOutput{writer, 60}, Lang: locale.English}
		if err := c.Confirm(strings.Repeat("配", 32)); err != failure || writes != failAt || in.Len() != 4 {
			t.Fatalf("failAt=%d err=%v writes=%d unread=%d", failAt, err, writes, in.Len())
		}
	}
	c := Console{In: bufio.NewReader(partialAnswer{failure}), Out: io.Discard, Lang: locale.English}
	if err := c.Confirm("Save?"); err != failure {
		t.Fatalf("读取失败时不得接受部分答案：%v", err)
	}
}

func TestPathFallbackSharesConfirmationReader(t *testing.T) {
	for _, tc := range []struct {
		lang   locale.Language
		answer string
		want   error
	}{
		{locale.English, " YeS ", nil},
		{locale.English, "是", interaction.ErrCancelled},
		{locale.SimplifiedChinese, "是", nil},
		{locale.SimplifiedChinese, "", interaction.ErrCancelled},
	} {
		var out bytes.Buffer
		in := strings.NewReader("  目录 A/config  \n" + tc.answer + "\nnext")
		c := Console{In: bufio.NewReader(in), Out: &out, Lang: tc.lang}
		got, err := c.AskLocalImportPath(in, false, "Path: ")
		if err != nil || got != "目录 A/config" || out.String() != "Path: " {
			t.Fatalf("path=%q err=%v output=%q", got, err, out.String())
		}
		if err := c.Confirm("Save?"); !errors.Is(err, tc.want) {
			t.Fatalf("answer=%q err=%v", tc.answer, err)
		}
		if next, err := c.Ask("Next: "); next != "next" || err != nil {
			t.Fatalf("next=%q err=%v", next, err)
		}
		if _, err := c.Ask("End: "); !errors.Is(err, interaction.ErrCancelled) {
			t.Fatalf("EOF: %v", err)
		}
	}
}
