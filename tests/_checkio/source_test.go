package checkio

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// 专用 Shell 协议仅豁免对应的原始写入。Schema、output.Machine 和
// process.Run 是独立入口，传递流不等于命令直接写流。
var rawProtocol = map[string][]string{
	"offline.go:writeMetadata":       {"fmt.Fprintln(out, cmd.Name())", "fmt.Fprintln(out, name)"},
	"zsh/completion.go:Complete":     {`fmt.Fprintf(out, "%s\n%s\n", entry.ID, presentation.Display(entry.Name))`},
	"zsh/shortcut.go:Shortcut":       {"fmt.Fprintln(o.Out, path)"},
	"path/command.go:WriteEffective": {`output.Raw(out, value+"\n")`},
	"path/command.go:New":            {`output.Raw(o.Out, o.Directory.ConfigPath(id)+"\n")`},
	"current/output.go:current": {
		`a.Raw(fmt.Sprintf("%s\n%s\n%s\n", presentation.Display(name), presentation.Display(details.Context), presentation.Display(details.Namespace)))`,
		`a.Raw(presentation.Display(value) + "\n")`,
	},
}

func name(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	}
	return ""
}

func (c *checker) scan(file string, f *ast.File) {
	commands := strings.HasPrefix(file, "internal/commands/")
	imports := map[string]string{}
	for _, imp := range f.Imports {
		pkg, _ := strconv.Unquote(imp.Path.Value)
		local := path.Base(pkg)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		imports[local] = path.Base(pkg)
	}
	var fn string
	allowed := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			fn = x.Name.Name
		case *ast.Ident:
			if x.Name == "Bilingual" {
				c.report(x, "禁止 Bilingual")
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL {
				key, _ := literal(x.Y)
				if (file == "internal/cli/console/console.go" && key == "是") ||
					(file == "internal/interaction/probe_status.go" && key == "服务可用") {
					allowed[x.Y] = true
				}
			}
		case *ast.BasicLit:
			if text, ok := literal(x); ok && !allowed[x] && strings.ContainsFunc(text, func(r rune) bool {
				return unicode.Is(unicode.Han, r)
			}) {
				c.report(x, "禁止内联中文译文")
			}
		case *ast.CallExpr:
			if commands && writesStream(x, imports) {
				var buf bytes.Buffer
				_ = format.Node(&buf, c.pos, x)
				key := strings.TrimPrefix(file, "internal/commands/") + ":" + fn
				if !slices.Contains(rawProtocol[key], buf.String()) {
					c.report(x, "命令直接写流，请使用 cli/output")
				}
			}
			c.checkKey(x, file, fn)
		}
		return true
	})
}

func writesStream(call *ast.CallExpr, imports map[string]string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return name(call.Fun) == "print" || name(call.Fun) == "println"
	}
	receiver := name(sel.X)
	pkg := imports[receiver]
	if pkg == "" {
		pkg = receiver
	}
	switch pkg + "." + sel.Sel.Name {
	case "view.New", "view.NewPreview", "fmt.Print", "fmt.Println", "fmt.Printf", "fmt.Fprint", "fmt.Fprintln", "fmt.Fprintf",
		"io.WriteString", "io.Copy", "io.CopyN", "io.CopyBuffer", "log.Print", "log.Printf", "log.Println":
		return true
	}
	switch sel.Sel.Name {
	case "Write", "WriteString", "WriteByte", "WriteRune":
		// view.UI.Write(prefix, continuation, text, role, wrap) 只负责排版。
		return !(sel.Sel.Name == "Write" && len(call.Args) == 5) && !buffer(sel.X)
	case "Raw", "Print", "Println", "Printf", "PrintErr", "PrintErrln", "PrintErrf":
		return true
	}
	return false
}

func buffer(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	if !ok || id.Obj == nil {
		return false
	}
	spec, ok := id.Obj.Decl.(*ast.ValueSpec)
	return ok && (name(spec.Type) == "Builder" || name(spec.Type) == "Buffer")
}

func (c *checker) checkKey(call *ast.CallExpr, file, fn string) {
	fun := call.Fun
	if id, ok := fun.(*ast.Ident); ok && id.Obj != nil {
		if assign, ok := id.Obj.Decl.(*ast.AssignStmt); ok && len(assign.Rhs) == 1 {
			fun = assign.Rhs[0]
		}
	}
	if len(call.Args) == 0 {
		return
	}
	key := call.Args[0]
	ctx := ""
	method := name(fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		switch name(sel.X) {
		case "errs":
			method = "errs." + method
		case "errors":
			if method == "New" && (path.Base(file) == "known_errors.go" || file == "internal/storage/transaction_errors.go") {
				method = "errs.New"
			}
		}
	}
	switch method {
	case "ErrorText":
		if len(call.Args) != 3 {
			return
		}
		key = call.Args[2]
	case "ExactCommand", "FlagCommand", "errs.Wrap", "errs.Wrapf", "PublicError", "Noticef":
		if len(call.Args) < 2 {
			return
		}
		key = call.Args[1]
	case "TextContext":
		if len(call.Args) < 2 {
			return
		}
		ctx, key = name(key), call.Args[1]
	case "Format":
		sel, ok := fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		if len(call.Args) == 1 && name(sel.X) != "lang" && name(sel.X) != "Lang" {
			return // time.Time.Format 和 protocol.Format
		}
	case "Field":
		// 帮助页左列是按键；动态字段可传已翻译并完成排版的标签。
		if text, fixed := literal(key); !fixed || text == "ID" || (file == "internal/tui/navigation.go" && fn == "help") {
			return
		}
	case "Text", "Startup", "Info", "Infof", "Success", "Successf", "Warning", "Warningf", "Confirm", "Result", "Label",
		"errs.New", "errs.Newf", "MessageKey":
	default:
		return
	}
	text, fixed := literal(key)
	if !fixed {
		switch expr := key.(type) {
		case *ast.BinaryExpr:
			if expr.Op == token.ADD {
				c.report(key, "禁止动态拼键")
			}
		case *ast.CallExpr:
			switch name(expr.Fun) {
			case "Sprintf", "Sprint", "Join":
				c.report(key, "禁止动态拼键")
			}
		}
		return
	}
	if file == "internal/settings/settings.go" && (method == "errs.Wrapf" || method == "errs.Newf") {
		// 启动时仅拼接路径和已有双语提示，内层 Startup 仍须查表。
		switch text {
		case "%s %q: %s", "%s %q", "%s: %q", "%s: %s":
			return
		}
	}
	if !c.catalog[message{ctx, text}] {
		if ctx != "" {
			c.report(key, "缺少语境译文 "+ctx+" "+strconv.Quote(text))
		} else {
			c.report(key, "缺少译文 "+strconv.Quote(text))
		}
	}
}
