package errs

import (
	"errors"
	"fmt"
	"testing"
)

func TestDiagnosticsKeepCausePrivate(t *testing.T) {
	cause := errors.New("token: private")
	if got := Newf("%v %v", cause, []byte("private")); got.Error() != "? ?" {
		t.Fatal("诊断不应保存或格式化非公开对象")
	}
	args := []any{"a\nb"}
	first := Wrapf(cause, "invalid %q", args...)
	args[0] = cause
	err := Join(Target("one", first), New("second"))
	lines := Diagnostics(err)
	if len(lines) != 2 || lines[0].Target() != "one" || lines[1].Template() != "second" {
		t.Fatalf("诊断顺序或目标错误：%v", lines)
	}
	lines[0].Args()[0] = cause
	if !errors.Is(err, cause) || err.Error() != "one: invalid \"a\\nb\"\nsecond" {
		t.Fatal("错误链或参数被修改")
	}
	if got := Diagnostics(Wrap(err, "outer")); len(got) != 1 || got[0].Template() != "outer" {
		t.Fatal("外层说明必须优先")
	}
	if Wrap(nil, "failure") != nil || Join() != nil || Diagnostics(fmt.Errorf("private: %w", err)) != nil {
		t.Fatal("不可伪造失败或穿透未知包装")
	}
}

func TestPrimaryDiagnosticRespectsOuterSelection(t *testing.T) {
	inner := New("private stage")
	outer := Wrap(inner, "public stage")
	cleanup := errors.New("close")
	wrapped := fmt.Errorf("token: private: %w", errors.Join(outer, cleanup))
	public := PrimaryDiagnostic(wrapped)
	if public == nil || public.Error() != "public stage" || !errors.Is(public, wrapped) || !errors.Is(public, cleanup) {
		t.Fatal("必须复用外层诊断并保留全部原因")
	}
	if PrimaryDiagnostic(outer) != outer || PrimaryDiagnostic(errors.Join(cleanup, outer)) != nil ||
		Primary(nil) != nil || Target("one", cleanup) != cleanup {
		t.Fatal("不能将次要原因或未知错误当作主诊断")
	}
}
