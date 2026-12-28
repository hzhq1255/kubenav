package console

import (
	"bufio"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestSSHCancelledBeforeAuthentication(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := AuthenticateSSH(ctx, func(int) error {
		t.Fatal("已取消仍请求认证")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSSHRestoreRejectsPipe(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer out.Close()
	if err := RestoreSSHState(int(in.Fd()), nil); err == nil || err.Error() != "cannot restore SSH foreground process group" {
		t.Fatalf("无法确认前台进程组时不应恢复终端：%v", err)
	}
}

func TestSSHChoiceUsesBufferedInput(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer out.Close()
	c := Console{In: bufio.NewReader(strings.NewReader("2\ny\n"))}
	if _, err := c.In.Peek(4); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	menu := c.SSHChoice(ctx, in)
	if menu.In == c.In {
		t.Fatal("编号菜单没有隔离输入")
	}
	if got, err := menu.In.ReadString('\n'); err != nil || got != "2\n" {
		t.Fatalf("已有缓冲内容不应等待管道：%q %v", got, err)
	}
	if got, err := c.In.ReadString('\n'); err != nil || got != "y\n" {
		t.Fatalf("确认输入被预读：%q %v", got, err)
	}
	if _, err := menu.In.ReadByte(); !errors.Is(err, context.Canceled) {
		t.Fatalf("缓冲用尽后应响应取消：%v", err)
	}
}

func TestSSHChoiceCancellation(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if CanAuthenticateSSH(in, out) {
		t.Fatal("管道允许交互")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := sshChoiceReader{ctx, bufio.NewReader(in), int(in.Fd())}
	if _, err := out.WriteString("1\ny\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || line != "1\n" {
		t.Fatal("选择输入读取失败")
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if line, err := reader.in.ReadString('\n'); err != nil || line != "y\n" {
		t.Fatal("写入确认内容发生变化")
	}
	cancel()
	if _, err := reader.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatal("取消未中止编号选择")
	}
}
