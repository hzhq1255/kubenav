package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/spf13/cobra"
)

type pathLookup interface {
	LookupEntries() ([]catalog.Entry, error)
}

func (a app) exact(query string) (string, error) {
	entries, err := a.directory.Entries()
	if err != nil {
		return "", err
	}
	return catalog.ExactID(entries, query)
}

func (a app) pathCommand() *cobra.Command {
	return exactCommand("path [NAME|ID]", "Print the effective or managed config path", func(args []string) error {
		if len(args) != 1 {
			return flagSyntax
		}
		entries, err := a.lookup.LookupEntries()
		if err != nil {
			return err
		}
		id, err := catalog.ExactID(entries, args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(a.out, a.directory.ConfigPath(id))
		return err
	})
}

// 菜单与子进程共用 stdin，不能让菜单预读选择行之后的内容。
type menuInput struct{ io.Reader }

func (m menuInput) Read(p []byte) (int, error) {
	return m.Reader.Read(p[:min(1, len(p))])
}

func (a app) processCommand(run bool) *cobra.Command {
	cmd := &cobra.Command{Use: "shell [NAME|ID]", Short: "Start an isolated shell"}
	var shell string
	if run {
		cmd.Use, cmd.Short = "run NAME|ID -- CMD [ARG...]", "Run a command with an isolated config"
	} else {
		cmd.Flags().StringVar(&shell, "shell", "", "Interactive shell executable")
	}
	ns := cmd.Flags().StringP("namespace", "n", "", "Namespace for this copy")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("namespace") {
			if err := kube.ValidateNamespace(*ns); err != nil {
				return err
			}
		}
		if run {
			dash := cmd.ArgsLenAtDash()
			if dash == 0 && len(args) > 1 && strings.HasPrefix(args[0], "-") && args[1] == "--" {
				args = append(args[:1:1], args[2:]...)
				dash = 1
			}
			if dash != 1 || len(args) < 2 || args[1] == "" {
				return flagSyntax
			}
			id, err := a.exact(args[0])
			if err != nil {
				return err
			}
			return a.launch("run", id, *ns, args[1:])
		}
		if len(args) > 1 {
			return flagSyntax
		}
		scope, err := a.runtime.Scope()
		if err != nil {
			return err
		}
		if scope == "run" {
			return errors.New("cannot start shell inside run")
		}
		if cmd.Flags().Changed("shell") {
			if scope == "session" {
				return errors.New("exit the session before specifying --shell")
			}
			if shell == "" {
				return flagSyntax
			}
		} else if shell = os.Getenv("SHELL"); shell == "" {
			shell = "/bin/sh"
		}
		a.console.in = bufio.NewReader(menuInput{a.stdin})
		item, err := a.chooseWithTitle(strings.Join(args, ""), "Current session · Choose a context")
		if err != nil {
			return err
		}
		return a.launch("session", item.ID, *ns, []string{shell, "-i"})
	}
	return cmd
}

type childStatus int

func (s childStatus) Error() string { return fmt.Sprintf("child exited with status %d", s) }

func (a app) launch(scope, id, ns string, argv []string) (err error) {
	l, err := a.runtime.Open(scope, id, ns)
	if err != nil {
		return err
	}
	if scope == "session" && a.local {
		return newCLIUI(a.out, a.lang).result("Switched session", id, uiSuccess)
	}
	defer func() {
		if e := a.runtime.Close(l); e != nil {
			if err == nil {
				err = e
			} else {
				newCLIUI(a.console.out, a.lang).note(a.lang.text("Session cleanup failed"), uiWarning)
			}
		}
	}()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.stdin, a.out, a.console.out
	cmd.Env = append(os.Environ(), "KUBECONFIG="+l.Path, "KUBENAV_SESSION="+l.ID)
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGQUIT)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return err
	}
	// 等待进程异常退出后，仍在运行的直接子进程继续持有副本。
	if err := a.runtime.Attach(l, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	l.Owner = cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return err
			}
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				return childStatus(128 + int(status.Signal()))
			}
			return childStatus(exit.ExitCode())
		}
	}
}
