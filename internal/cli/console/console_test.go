package console

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestImportConfirmIgnoresAnswerAfterShortWrite(t *testing.T) {
	t.Setenv("TERM", "xterm")
	in := strings.NewReader("y\n")
	writer := pathTestWriter(func(p []byte) (int, error) {
		if bytes.Contains(p, []byte("Enter Cancel")) {
			return len(p) - 1, nil
		}
		return len(p), nil
	})
	c := Console{In: bufio.NewReader(in), Out: tableOutput{writer, 60}, Lang: i18n.English}
	if err := c.ConfirmImport("Write?"); !errors.Is(err, io.ErrShortWrite) || in.Len() != 2 {
		t.Fatalf("err=%v unread=%d", err, in.Len())
	}
}

func TestImportConfirmDefaultCancel(t *testing.T) {
	t.Setenv("TERM", "xterm")
	for _, answer := range []string{"", "y", "是"} {
		var out bytes.Buffer
		c := Console{In: bufio.NewReader(strings.NewReader(answer + "\n")), Out: tableOutput{&out, 60}, Lang: i18n.SimplifiedChinese}
		err := c.ConfirmImport("确认写入？")
		if (answer == "" && !errors.Is(err, interaction.ErrCancelled)) || (answer != "" && err != nil) || !strings.Contains(out.String(), "y/是 写入  ·  Enter 取消") {
			t.Fatalf("%q %v %q", answer, err, out.String())
		}
	}
}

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
		c := Console{In: bufio.NewReader(in), Out: tableOutput{writer, 60}, Lang: i18n.English}
		if err := c.Confirm(strings.Repeat("配", 32)); err != failure || writes != failAt || in.Len() != 4 {
			t.Fatalf("failAt=%d err=%v writes=%d unread=%d", failAt, err, writes, in.Len())
		}
	}
	c := Console{In: bufio.NewReader(partialAnswer{failure}), Out: io.Discard, Lang: i18n.English}
	if err := c.Confirm("Save?"); err != failure {
		t.Fatalf("读取失败时不得接受部分答案：%v", err)
	}
}

func TestPathFallbackSharesConfirmationReader(t *testing.T) {
	for _, tc := range []struct {
		lang   i18n.Language
		answer string
		want   error
	}{
		{i18n.English, " YeS ", nil},
		{i18n.English, "是", interaction.ErrCancelled},
		{i18n.SimplifiedChinese, "是", nil},
		{i18n.SimplifiedChinese, "", interaction.ErrCancelled},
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
