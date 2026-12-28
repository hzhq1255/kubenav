package console

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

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
