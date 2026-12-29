package protocol

import (
	"errors"
	"io"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment"
)

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestMachineWriteFailure(t *testing.T) {
	for _, format := range []Format{JSON, YAML} {
		if err := Write(failedWriter{}, []Entry{}, format); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%s: %v", format, err)
		}
	}
	if err := Write(io.Discard, []Entry{}, "table"); err == nil {
		t.Fatal("机器编码器接受了人读表格格式")
	}
}

func TestEmptyIDIsNeverGlobalDefault(t *testing.T) {
	items := Entries([]environment.Item{{}}, "", func(string) string { return "" })
	if len(items) != 1 || items[0].GlobalDefault {
		t.Fatal("缺少默认配置和条目 ID 时不能标记为全局默认")
	}
}
