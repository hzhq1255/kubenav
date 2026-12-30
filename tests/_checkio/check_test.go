package checkio

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 单独运行，避免 ./... 的测试缓存掩盖被扫描包中的改动。
func TestRepository(t *testing.T) {
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS("../.."), "internal", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile("../../" + path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range check(files) {
		t.Error(issue)
	}
}

type message struct{ context, text string }

type checker struct {
	pos     *token.FileSet
	catalog map[message]bool
	issues  []string
}

func (c *checker) report(n ast.Node, reason string) {
	c.issues = append(c.issues, c.pos.Position(n.Pos()).String()+": "+reason)
}

func check(files map[string]string) []string {
	c := checker{pos: token.NewFileSet(), catalog: map[message]bool{}}
	const dir = "internal/common/i18n"
	sources := map[string]*ast.File{}
	for path, src := range files {
		f, err := parser.ParseFile(c.pos, path, src, 0)
		if err != nil {
			c.issues = append(c.issues, err.Error())
			continue
		}
		if path == dir+"/zh.go" {
			c.readCatalog(f)
			continue
		}
		sources[path] = f
	}
	if len(c.catalog) == 0 {
		c.issues = append(c.issues, dir+"/zh.go: 未读取到译表")
	}
	for path, f := range sources {
		for _, imp := range f.Imports {
			if strings.HasSuffix(imp.Path.Value, `/internal/common/locale"`) {
				c.report(imp, "仍引用旧包 common/locale")
			}
		}
		c.scan(path, f)
	}
	slices.Sort(c.issues)
	return c.issues
}

// 只解析固定字符串、同文件常量及其拼接。动态标签由行为测试覆盖。
func literal(expr ast.Expr) (string, bool) {
	switch x := expr.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.Ident:
		if x.Obj != nil && x.Obj.Kind == ast.Con {
			if spec, ok := x.Obj.Decl.(*ast.ValueSpec); ok && len(spec.Values) == 1 {
				return literal(spec.Values[0])
			}
		}
	case *ast.BinaryExpr:
		a, left := literal(x.X)
		b, right := literal(x.Y)
		return a + b, x.Op == token.ADD && left && right
	case *ast.ParenExpr:
		return literal(x.X)
	}
	return "", false
}

func (c *checker) readCatalog(f *ast.File) {
	context := map[*ast.CompositeLit]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		table, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, entry := range table.Elts {
			pair, ok := entry.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if id, ok := pair.Key.(*ast.Ident); ok && id.Name == "defaultContext" {
				// 默认表可在同文件以独立变量声明。
				continue
			}
			if sub, ok := pair.Value.(*ast.CompositeLit); ok {
				if id, ok := pair.Key.(*ast.Ident); ok && id.Name != "defaultContext" {
					context[sub] = id.Name
				}
				continue
			}
			key, fixed := literal(pair.Key)
			zh, translated := literal(pair.Value)
			if !fixed || !translated || strings.TrimSpace(zh) == "" {
				c.report(pair, "缺少译文或无法解析固定键 "+strconv.Quote(key))
				continue
			}
			c.catalog[message{context[table], key}] = true
			a, b := placeholders(key), placeholders(zh)
			if a == nil || b == nil || !slices.Equal(a, b) {
				c.report(pair, "占位符不匹配 "+strconv.Quote(key))
			}
		}
		return true
	})
}

// 支持固定宽度、精度和显式参数重排；未识别的格式必须人工核对。
var verb = regexp.MustCompile(`^%[-+# 0]*[0-9]*(?:\.[0-9]+)?(?:\[([1-9][0-9]*)\])?([vTtbcdoOqxXUeEfFgGspw])`)

func placeholders(s string) []string {
	args := []string{}
	index := 1
	for {
		_, rest, found := strings.Cut(s, "%")
		if !found {
			slices.Sort(args)
			return args
		}
		if strings.HasPrefix(rest, "%") {
			args = append(args, "%%")
			s = rest[1:]
			continue
		}
		match := verb.FindStringSubmatch("%" + rest)
		if match == nil {
			return nil
		}
		if match[1] != "" {
			index, _ = strconv.Atoi(match[1])
		}
		args = append(args, strconv.Itoa(index)+match[2])
		index++
		s = rest[len(match[0])-1:]
	}
}
