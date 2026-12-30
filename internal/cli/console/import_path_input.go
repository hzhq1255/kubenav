package console

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2/terminfo"
	_ "github.com/gdamore/tcell/v2/terminfo/base" // 独立使用路径编辑器时也注册基础终端能力。
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
	"github.com/rivo/uniseg"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func (c Console) AskLocalImportPath(stdin io.Reader, terminal bool, prompt string) (string, error) {
	in, ok := stdin.(*os.File)
	out, outputFile := c.Out.(*os.File)
	if !ok || !outputFile || !terminal || !view.IsTerminal(out) ||
		os.Getenv("TERM") == "dumb" || !samePathTerminal(in, out) {
		return c.Ask(prompt)
	}
	fd := int(in.Fd())
	if group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err != nil || group != unix.Getpgrp() {
		return c.Ask(prompt)
	}
	// 仅路径字段使用逐键输入；离开时先恢复，再显示后续预览/确认。
	return c.editLocalImportPath(in, out, prompt)
}

func samePathTerminal(in, out *os.File) bool {
	from, inErr := in.Stat()
	to, outErr := out.Stat()
	return inErr == nil && outErr == nil && os.SameFile(from, to)
}

func (c Console) editLocalImportPath(in, out *os.File, prompt string) (value string, err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGTSTP, syscall.SIGQUIT)
	defer stop()
	fd := int(in.Fd())
	outFD := int(out.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", errors.New(presentation.Bilingual(c.Lang, "Cannot start local path editing.", "无法开始编辑本地路径。"))
	}
	enable, disable := pathPasteMode(os.Getenv("TERM"))
	defer func() {
		restoreErr := term.Restore(fd, state)
		var modeErr error
		if disable != "" {
			// 先恢复 termios，再尽力交还终端输入模式；挂起的输出不能拖住恢复。
			cleanup, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			defer cancel()
			_, modeErr = io.WriteString(pathTerminalOutput{outFD, cleanup.Err}, disable)
		}
		if restoreErr != nil || (modeErr != nil && err == nil) {
			value, err = "", errors.New(presentation.Bilingual(c.Lang, "Cannot restore the terminal after local path editing.", "编辑本地路径后无法恢复终端。"))
		} else if err == nil && ctx.Err() != nil {
			value, err = "", interaction.ErrCancelled
		}
	}()
	if enable != "" {
		if _, err := io.WriteString(pathTerminalOutput{outFD, ctx.Err}, enable); err != nil {
			if ctx.Err() != nil {
				return "", interaction.ErrCancelled
			}
			return "", err
		}
	}
	return c.readLocalImportTerminal(ctx, in, outFD, prompt)
}

func (c Console) readLocalImportTerminal(ctx context.Context, in *os.File, outFD int, prompt string) (string, error) {
	r := pathKeyReader{ctx, c.In, in, int(in.Fd())}
	// 写出和收尾只看取消状态，不能从下一条提示中预读输入。
	c.Out = pathTerminalOutput{outFD, ctx.Err}
	value, err := c.readLocalImportPath(ctx, bufio.NewReader(r), r.ready, prompt, completion.LocalPathCompleter())
	if ctx.Err() != nil {
		return "", interaction.ErrCancelled
	}
	return value, err
}

const (
	pathPasteStart = "\x1b[200~"
	pathPasteEnd   = "\x1b[201~"
	maxPathBytes   = 4096
)

// 这对序列只开关输入模式，不设置颜色、清屏、重绘或移动光标。
func pathPasteMode(name string) (string, string) {
	ti, err := terminfo.LookupTerminfo(name)
	if err != nil || name == "dumb" {
		return "", ""
	}
	if ti.EnablePaste != "" {
		if ti.DisablePaste != "" && ti.PasteStart == pathPasteStart && ti.PasteEnd == pathPasteEnd {
			return ti.EnablePaste, ti.DisablePaste
		}
	} else if ti.Mouse != "" || ti.XTermLike {
		return "\x1b[?2004h", "\x1b[?2004l"
	}
	return "", ""
}

type pathKeyReader struct {
	ctx context.Context
	in  *bufio.Reader
	tty *os.File
	fd  int
}

func (r pathKeyReader) ready(ms int) (bool, error) {
	if err := r.ctx.Err(); err != nil {
		return false, err
	}
	if r.in.Buffered() > 0 {
		return true, nil
	}
	fds := []unix.PollFd{{Fd: int32(r.fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, ms)
	if errors.Is(err, unix.EINTR) {
		return false, nil
	}
	return n > 0, err
}

func (r pathKeyReader) Read(p []byte) (int, error) {
	for {
		ready, err := r.ready(100)
		if err != nil {
			return 0, err
		}
		if ready {
			// 不把 Enter 后的输入从原 console 抢走。
			if r.in.Buffered() > 0 {
				return MenuInput{r.in}.Read(p)
			}
			return MenuInput{r.tty}.Read(p)
		}
	}
}

// 单独的 Esc 取消。一旦确定是 CSI/SS3，就读完序列（等待可由信号取消）。
func readPathEscape(in *bufio.Reader, ready func(int) (bool, error)) (string, error) {
	if in.Buffered() == 0 {
		if ok, err := ready(40); !ok || err != nil {
			return "", err
		}
	}
	start, err := in.Peek(1)
	if err != nil {
		return "", err
	}
	if start[0] != '[' && start[0] != 'O' {
		return "", nil
	}
	seq := []byte{'\x1b', start[0]}
	in.Discard(1)
	for range 32 {
		next, err := in.ReadByte()
		if err != nil {
			return "", err
		}
		if next < 0x20 || next > 0x7e {
			return "", nil
		}
		seq = append(seq, next)
		if next >= 0x40 {
			return string(seq), nil
		}
	}
	return "", nil
}

// 粘贴的内容绝不作为按键解释；即使内容已被拒绝，也消费到结束标记。
func readPathPaste(in *bufio.Reader, budget int) (string, bool, error) {
	var value strings.Builder
	var matched int
	valid := true
	for {
		b, err := in.ReadByte()
		if err != nil {
			return "", false, err
		}
		if b == pathPasteEnd[matched] {
			matched++
			if matched == len(pathPasteEnd) {
				text := value.String()
				return text, valid && completion.SafePathText(text), nil
			}
			continue
		}
		if matched > 0 { // 不是结束标记的 ESC 本身也是非法内容。
			valid, matched = false, 0
		}
		if b == pathPasteEnd[0] {
			matched = 1
		} else if b < ' ' || b == 127 || value.Len() >= budget {
			valid = false
		} else if valid {
			value.WriteByte(b)
		}
	}
}

type pathRawOutput struct{ io.Writer }

type pathTerminalOutput struct {
	fd    int
	check func() error
}

func (w pathTerminalOutput) TerminalWidth() int {
	width, _, _ := term.GetSize(w.fd)
	return width
}

func (w pathTerminalOutput) Write(p []byte) (int, error) {
	// 当终端输出暂时不可写时仍检查取消，不修改借来的终端 fd 标志。
	fds := []unix.PollFd{{Fd: int32(w.fd), Events: unix.POLLOUT}}
	deadline := time.Now().Add(time.Second)
	written := 0
	for len(p) > 0 {
		if err := w.check(); err != nil {
			return written, err
		}
		if time.Now().After(deadline) {
			return written, os.ErrDeadlineExceeded
		}
		n, err := unix.Poll(fds, 40)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return written, err
		}
		if n == 0 {
			continue
		}
		if fds[0].Revents&unix.POLLOUT == 0 {
			return written, io.ErrClosedPipe
		}
		n, err = unix.Write(w.fd, p[:min(64, len(p))])
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		if err != nil {
			return written, err
		}
		if n == 0 {
			return written, io.ErrShortWrite
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func (w pathRawOutput) Write(p []byte) (int, error) {
	// raw 模式下终端不再把 LF 转成 CRLF。
	text := strings.ReplaceAll(string(p), "\n", "\r\n")
	n, err := io.WriteString(w.Writer, text)
	if err != nil {
		return 0, err
	}
	if n != len(text) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

func (c Console) readLocalImportPath(ctx context.Context, in *bufio.Reader, ready func(int) (bool, error), prompt string, completer *completion.PathCompleter) (string, error) {
	out := pathRawOutput{c.Out}
	ui := func() view.UI {
		u := view.New(c.Out, c.Lang)
		u.Out, u.ANSI = out, false
		return u
	}
	if err := ui().Note(presentation.Bilingual(c.Lang, "Enter continue · Esc / Ctrl+C cancel · Tab complete path", "Enter 继续 · Esc / Ctrl+C 取消 · Tab 补全路径"), presentation.Plain); err != nil {
		return "", err
	}
	if err := ui().Note(strings.TrimSpace(prompt), presentation.Plain); err != nil {
		return "", err
	}
	value := ""
	if _, err := fmt.Fprint(out, "> "); err != nil {
		return "", err
	}
	finish := func(value string, err error) (string, error) {
		if ctx.Err() != nil {
			return "", interaction.ErrCancelled
		}
		if _, outputErr := fmt.Fprintln(out); outputErr != nil {
			return "", outputErr
		}
		if ctx.Err() != nil {
			return "", interaction.ErrCancelled
		}
		return value, err
	}
	// 新行保留终端记录，在 NO_COLOR 下也不需要发送光标控制。
	reprint := func(note presentation.Note, candidates []string) error {
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
		u := ui()
		if note.Text != "" {
			if err := u.Note(note.Text, note.Role); err != nil {
				return err
			}
		}
		for _, name := range candidates {
			for _, line := range completion.PathCandidateLines(name, u.Width) {
				if ctx.Err() != nil {
					return interaction.ErrCancelled
				}
				if _, err := fmt.Fprintln(out, line); err != nil {
					return err
				}
			}
		}
		_, err := fmt.Fprint(out, "> "+value)
		return err
	}
	readFailure := func(err error) (string, error) {
		if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
			return finish("", interaction.ErrCancelled)
		}
		return finish("", errors.New(presentation.Bilingual(c.Lang, "Cannot read the local path.", "无法读取本地路径。")))
	}
	var request completion.PathRequest
	defer request.Discard()
	for {
		if ctx.Err() != nil {
			return finish("", interaction.ErrCancelled)
		}
		if in.Buffered() == 0 {
			available, err := ready(40)
			if err != nil {
				return readFailure(err)
			}
			if !available {
				if completed, ok := request.Take(); ok {
					note := completed.Feedback(c.Lang, value)
					added := completed.Value[len(value):]
					value = completed.Value
					if note.Text != "" {
						err = reprint(note, completed.Candidates)
					} else {
						_, err = fmt.Fprint(out, added)
					}
					if err != nil {
						return "", err
					}
				}
				continue
			}
		}
		key, size, err := in.ReadRune()
		if err != nil {
			return readFailure(err)
		}
		switch key {
		case '\r', '\n':
			return finish(value, nil)
		case 3, 26: // Ctrl+C、Ctrl+Z：不在终端仍处于 raw 模式时挂起。
			return finish("", interaction.ErrCancelled)
		case 4: // Ctrl+D
			if value == "" {
				return finish("", interaction.ErrCancelled)
			}
		case 27:
			seq, err := readPathEscape(in, ready)
			if err != nil {
				return readFailure(err)
			}
			if seq == "" {
				return finish("", interaction.ErrCancelled)
			}
			if seq == pathPasteStart {
				request.Discard()
				text, valid, err := readPathPaste(in, maxPathBytes-len(value))
				if err != nil {
					return readFailure(err)
				}
				if !valid {
					note := presentation.Note{Text: presentation.Bilingual(c.Lang, "Paste a single path without control characters (up to 4096 bytes).", "请粘贴不含控制字符的单行路径（最多 4096 字节）。"), Role: presentation.Warning}
					if err := reprint(note, nil); err != nil {
						return "", err
					}
				} else {
					value += text
					if _, err := fmt.Fprint(out, text); err != nil {
						return "", err
					}
				}
			}
		case '\t':
			if !request.Active() {
				request = completer.Start(ctx, value, nil)
				if !request.Active() {
					err = reprint(completion.PathLookupBusy(c.Lang), nil)
				}
			}
		case 8, 127, 21: // Backspace、Delete（常见退格编码）、Ctrl+U
			if value == "" {
				continue
			}
			request.Discard()
			end := 0
			if key != 21 {
				g := uniseg.NewGraphemes(value)
				for g.Next() {
					end, _ = g.Positions()
				}
			}
			value = value[:end]
			err = reprint(presentation.Note{}, nil)
		default:
			if key < ' ' {
				continue
			}
			if (key == utf8.RuneError && size == 1) || !completion.SafePathText(string(key)) {
				err = reprint(completion.UnsafePathNote(c.Lang), nil)
			} else if len(value)+size > maxPathBytes {
				err = reprint(presentation.Note{Text: presentation.Bilingual(c.Lang, "Path is too long (up to 4096 bytes).", "路径过长（最多 4096 字节）。"), Role: presentation.Warning}, nil)
			} else {
				request.Discard()
				value += string(key)
				_, err = fmt.Fprint(out, string(key))
			}
		}
		if err != nil {
			return "", err
		}
	}
}
