package commands

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func attempt(input string, args ...string) (string, error) {
	var output bytes.Buffer
	_, err := run(args, strings.NewReader(input), &output, &output)
	return output.String(), err
}

func invoke(t *testing.T, input string, args ...string) string {
	t.Helper()
	output, err := attempt(input, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, output)
	}
	return output
}

func newApp(home string, store storage.Store) app {
	return bindApp(wiring.Bind(home, store))
}

func testApp(env commandtest.Sandbox, lang locale.Language) app {
	a := newApp(env.Home, env.Store)
	a.lang = lang
	return a
}
