package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"

	"sigs.k8s.io/yaml"
)

// 两种格式都与同一份预期比较，保留缺字段、null 和空数组之间的差别。
func checkMachineProbe(t *testing.T, env commandtest.Sandbox, target string, exit int, diagnosticID string, want ...map[string]any) {
	t.Helper()
	for _, format := range []string{"json", "yaml"} {
		t.Run(target+"/"+format, func(t *testing.T) {
			if format == "yaml" {
				clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
				t.Cleanup(func() { clitest.Put(t, env.SettingsPath, `{"language":"en"}`) })
				t.Setenv("COLUMNS", "60")
				t.Setenv("NO_COLOR", "1")
			}
			args := []string{"probe", "-o", format}
			if target != "" {
				args = append(args, target)
			}
			in := strings.NewReader("1\n")
			var out, diag bytes.Buffer
			code := commands.Execute(args, in, &out, &diag)
			if strings.Contains(out.String(), "probe-private-") || strings.Contains(diag.String(), "probe-private-") {
				t.Fatal("探测输出泄露了合成凭据或响应内容")
			}
			if code != exit || in.Len() != 2 || (diag.Len() == 0) != (exit == 0) || !strings.Contains(diag.String(), diagnosticID) {
				t.Fatalf("退出码=%d，剩余输入=%d，诊断=%q", code, in.Len(), diag.String())
			}
			if len(want) == 0 {
				if out.Len() != 0 {
					t.Fatal("未发起探测时 stdout 应为空")
				}
				return
			}
			var rows []map[string]any
			var err error
			if format == "json" {
				err = json.Unmarshal(out.Bytes(), &rows)
			} else {
				err = yaml.Unmarshal(out.Bytes(), &rows)
			}
			if err != nil || len(rows) != len(want) {
				t.Fatalf("预期 %d 行，得到 %d 行，解码错误：%v", len(want), len(rows), err)
			}
			for _, expected := range want {
				var got map[string]any
				for _, row := range rows {
					if row["id"] == expected["id"] {
						got = row
					}
				}
				if !reflect.DeepEqual(got, expected) {
					t.Errorf("探测结果=%v，预期=%v", got, expected)
				}
			}
		})
	}
}

func TestProbeMachineTargets(t *testing.T) {
	env := commandtest.Isolate(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/version"):
			fmt.Fprint(w, `{"gitVersion":"v1.35.0"}`)
		case strings.HasPrefix(r.URL.Path, "/denied/"):
			http.Error(w, "probe-private-error", http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, "/v1/"):
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"probe-private-user"}}}`)
		}
	}))
	defer server.Close()
	add := func(source, name string) string {
		t.Helper()
		path := filepath.Join(env.Home, source)
		clitest.Put(t, path, commandtest.Config(server.URL+"/"+source, "probe-private-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
		for _, entry := range commandtest.Entries(t, env.Store) {
			if entry.Source.Locator == path {
				return entry.ID
			}
		}
		t.Fatalf("未找到导入来源 %s", source)
		return ""
	}
	id := add("allowed", "Team")
	service := map[string]any{"status": "available", "version": "v1.35.0"}
	verified := map[string]any{"status": "verified", "attempts": []any{
		map[string]any{"apiVersion": "v1", "httpStatus": float64(404)},
		map[string]any{"apiVersion": "v1beta1", "httpStatus": float64(201)},
	}}
	ok := map[string]any{"id": id, "name": "Team", "service": service, "authentication": verified, "success": true}
	checkMachineProbe(t, env, "Team", 0, "", ok)
	checkMachineProbe(t, env, "--all", 0, "", ok)
	invoke(t, "", "use", "Team")
	checkMachineProbe(t, env, "", 0, "", ok)
	// 与受管配置内容相同的源文件仍是库外配置。
	t.Setenv("KUBECONFIG", filepath.Join(env.Home, "allowed"))
	checkMachineProbe(t, env, "", 0, "", map[string]any{
		"id": nil, "name": "shared", "service": service, "authentication": verified, "success": true,
	})

	before := requests.Load()
	checkMachineProbe(t, env, "Tea", 1, "")
	denied := add("denied", "Team")
	checkMachineProbe(t, env, "Team", 1, "")
	if requests.Load() != before {
		t.Fatal("仅模糊命中或名称歧义时发出了请求")
	}
	checkMachineProbe(t, env, id, 0, "", ok)
	broken := add("broken", "Broken")
	clitest.Put(t, env.Store.Path(broken), "probe-private-damaged")
	checkMachineProbe(t, env, "--all", 1, broken, ok, map[string]any{
		"id": denied, "name": "Team", "service": service, "success": false,
		"authentication": map[string]any{"status": "failed", "attempts": []any{
			map[string]any{"apiVersion": "v1", "httpStatus": float64(401)},
		}},
	})
}

func TestProbeMachineNoResponseAndExternalAuth(t *testing.T) {
	env := commandtest.Isolate(t)
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	path := filepath.Join(env.Home, "outside")
	t.Setenv("KUBECONFIG", path)
	data := commandtest.Config(server.URL, "probe-private-token")
	clitest.Put(t, path, data)
	checkMachineProbe(t, env, "", 1, "", map[string]any{
		"id": nil, "name": "shared", "success": false,
		"service": map[string]any{"status": "networkUnavailable", "version": ""},
		"authentication": map[string]any{"status": "networkUnavailable", "attempts": []any{
			map[string]any{"apiVersion": "v1", "httpStatus": nil},
		}},
	})

	marker := filepath.Join(env.Home, "probe-private-executed")
	clitest.Put(t, path, strings.Replace(data, `{token: "probe-private-token"}`, fmt.Sprintf(`
    exec:
      apiVersion: client.authentication.k8s.io/v1
      interactiveMode: Never
      command: /usr/bin/touch
      args: [%q]`, marker), 1))
	checkMachineProbe(t, env, "", 1, "", map[string]any{
		"id": nil, "name": "shared", "success": false,
		"service":        map[string]any{"status": "externalAuthenticationRequired", "version": ""},
		"authentication": map[string]any{"status": "notChecked", "attempts": []any{}},
	})
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("外部认证执行标记应不存在：%v", err)
	}
}
