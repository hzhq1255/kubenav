package checkio

import (
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	const catalog = `package i18n
const title = "Entries"
var zh = map[string]string{title:"条目数", "Search":"搜索", "Done %s %d %%":"完成 %[2]d %[1]s %%"}
var contexts = map[Context]map[string]string{Heading:{"Entries":"条目"}}`
	const command = "internal/commands/demo/run.go"
	for _, tc := range []struct{ path, code, want string }{
		{command, `import f "fmt"; func run(){ f.Fprintln(out,"hello") }`, "直接写流"},
		{command, `func run(){ o.ErrOut.Write(data); io.WriteString(out,s) }`, "直接写流"},
		{command, `func run(){ fmt.Println("oops") }`, "直接写流"},
		{command, `func run(){ output.Machine(o.Output,f,v); protocol.WriteSchema(out,typ); process.Run(in,out,errOut); var b strings.Builder; b.WriteString(s); u.Write(prefix,indent,text,style,true) }`, ""},
		{command, `func run(){ protocol.Write(out,v,f) }`, "直接写流"},
		{command, `func run(){ output.Raw(out,"hello") }`, "直接写流"},
		{command, `func run(){ view.New(o.Out, lang) }`, "直接写流"},
		{"internal/commands/offline.go", `func writeMetadata(){ fmt.Fprintln(out,cmd.Name()) }`, ""},
		{"internal/commands/offline.go", `func writeMetadata(){ fmt.Fprintln(out,"warning") }`, "直接写流"},
		{"internal/commands/path/command.go", `func WriteEffective(){ output.Raw(out,value+"\n") }`, ""},
		{"internal/commands/path/command.go", `func WriteEffective(){ io.WriteString(out,value+"\n") }`, "直接写流"},
		{command, `func run(){ presentation.Bilingual(lang,a,b) }`, "Bilingual"},
		{"internal/tui/help.go", `func run(){ choose("Open","\u6253开") }`, "内联中文"},
		{"internal/cli/console/console.go", `func run(){ if answer=="是" { pad("─") } }`, ""},
		{"internal/interaction/probe_status.go", `func run(){ if value=="服务可用" {} }`, ""},
		{command, `func run(){ lang.TextContext(i18n.Heading,"Entries"); lang.Text(key); lang.Format("Done %s %d %%",s,n) }`, ""},
		{command, `func run(){ lang.TextContext(i18n.Short,"Entries") }`, "缺少语境译文"},
		{command, `func run(){ lang.Text("Missing") }`, "缺少译文"},
		{"internal/kube/known_errors.go", `var errBad = errors.New("Missing")`, "缺少译文"},
		{"internal/storage/transaction_errors.go", `var errBad = errors.New("Missing")`, "缺少译文"},
		{"internal/importing/ssh.go", `var errInternal = errors.New("internal limit")`, ""},
		{command, `func run(){ o.Noticef(role,"Missing") }`, "缺少译文"},
		{command, `func run(){ tr:=lang.Text; tr("Missing") }`, "缺少译文"},
		{command, `func run(){ printer.Successf("Missing %d",n) }`, "缺少译文"},
		{command, `func run(){ cli.FlagCommand("cmd","Missing",run) }`, "缺少译文"},
		{command, `func run(){ interaction.Field("Missing",value) }`, "缺少译文"},
		{command, `func run(){ interaction.Field("ID",value); interaction.Field(fmt.Sprintf(lang.Text("Done %s %d %%"),s,n),value) }`, ""},
		{"internal/tui/navigation.go", `func help(){ interaction.Field("Enter",lang.Text("Entries")) }`, ""},
		{"internal/settings/settings.go", `func run(){ i18n.Startup("Missing") }`, "缺少译文"},
		{"internal/settings/settings.go", `func run(){ errs.Wrapf(err,"%s %q",i18n.Startup("Entries"),path) }`, ""},
		{"internal/settings/settings.go", `func run(){ errs.Wrapf(err,"%s %q",i18n.Startup("Missing"),path) }`, `缺少译文 "Missing"`},
		{"internal/tui/catalog.go", `func run(){ interaction.Field("Search",query) }`, ""},
		{command, `func run(){ errs.New("Missing") }`, "缺少译文"},
		{command, `func run(){ errs.Wrapf(err,"Missing %s",detail) }`, "缺少译文"},
		{command, `func run(){ errors.New("internal"); errs.Target("demo",err) }`, ""},
		{command, `func run(){ interaction.ErrorText(lang,err,"Missing") }`, "缺少译文"},
		{command, `func run(){ lang.Text("prefix "+name) }`, "动态拼键"},
		{command, `func run(){ lang.Text(fmt.Sprintf("x%s",name)) }`, "动态拼键"},
		{command, `import "example/internal/common/locale"`, "旧包"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"%s":"%d"}`, "占位符"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"%s %d":"%[1]d %[2]s"}`, "占位符"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"%s %%":"%s"}`, "占位符"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"%s %s":"%s"}`, "占位符"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"%s":"%s %"}`, "占位符"},
		{"internal/common/i18n/zh.go", `var z=map[string]string{"OK":""}`, "缺少译文"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			files := map[string]string{"internal/common/i18n/zh.go": catalog, tc.path: "package demo\n" + tc.code}
			got := strings.Join(check(files), "\n")
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
		})
	}
}
