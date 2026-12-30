package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"

	api "k8s.io/client-go/tools/clientcmd/api"
)

const (
	InvalidNamespaceList      = "invalid namespace list response"
	UnexpectedNamespaceStatus = "unexpected namespace list HTTP status"
)

// 分页大小、总条数和单页响应大小共同约束请求次数与内存占用。
const (
	namespacePageLimit   = 100
	maxNamespaces        = 500
	maxNamespacePageSize = 1 << 20
	maxNamespacePages    = 20
	defaultNamespaceList = 5 * time.Second
)

// ListError 表示命名空间列表失败的类别。调用方不解析文字，可据 Status 回退到离线候选。
// Status 只使用固定分类，消息中不带响应正文、token 或下游原始错误。
type ListError struct{ Status string }

func (e ListError) Error() string { return "cannot list namespaces: " + e.Status }

var dns1123Label = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

type NamespaceReason uint8

const (
	NamespaceEmpty NamespaceReason = iota + 1
	NamespaceTooLong
	NamespaceInvalidLabel
)

// NamespaceError 保留用户输入和校验原因，供界面选择诊断模板。
type NamespaceError struct {
	Name   string
	Reason NamespaceReason
}

func (e NamespaceError) Error() string {
	switch e.Reason {
	case NamespaceEmpty:
		return "namespace must not be empty"
	case NamespaceTooLong:
		return fmt.Sprintf("namespace %q must be at most 63 characters", e.Name)
	case NamespaceInvalidLabel:
		return fmt.Sprintf("namespace %q must be lowercase alphanumeric or '-', starting and ending alphanumeric", e.Name)
	}
	return "invalid namespace"
}

// ValidateNamespace 按 Kubernetes 的 DNS-1123 label 规则校验命名空间名称。
func ValidateNamespace(name string) error {
	switch {
	case name == "":
		return NamespaceError{Name: name, Reason: NamespaceEmpty}
	case len(name) > 63:
		return NamespaceError{Name: name, Reason: NamespaceTooLong}
	case !dns1123Label.MatchString(name):
		return NamespaceError{Name: name, Reason: NamespaceInvalidLabel}
	}
	return nil
}

// ListNamespaces 读取集群中的命名空间名称，只做一次带分页的列表请求。
// 与探测一致：不跟随重定向，不执行配置中的外部认证程序；请求失败只返回分类。
func ListNamespaces(ctx context.Context, config *api.Config, limit time.Duration) ([]string, error) {
	if limit <= 0 {
		limit = defaultNamespaceList
	}
	client, base, status := apiClient(config, limit)
	if status != "" {
		return nil, ListError{Status: status}
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	names := make([]string, 0, namespacePageLimit)
	seen := make(map[string]struct{}, namespacePageLimit)
	token := ""
	// 页数上限防止服务端重复返回同一个 continue 值时无限请求。
	for page := 0; page < maxNamespacePages; page++ {
		endpoint := base.JoinPath("api", "v1", "namespaces")
		query := url.Values{"limit": {strconv.Itoa(namespacePageLimit)}}
		if token != "" {
			query.Set("continue", token)
		}
		endpoint.RawQuery = query.Encode()
		pageNames, next, err := listNamespacePage(ctx, client, endpoint.String())
		if err != nil {
			return nil, err
		}
		for _, name := range pageNames {
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			names = append(names, name)
			if len(names) == maxNamespaces {
				break
			}
		}
		if len(names) >= maxNamespaces || next == "" {
			break
		}
		token = next
	}
	sort.Strings(names)
	return names, nil
}

func listNamespacePage(ctx context.Context, client *http.Client, endpoint string) ([]string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", ListError{Status: Invalid}
	}
	res, err := client.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return nil, "", ListError{Status: Timeout}
		case isTLS(err):
			return nil, "", ListError{Status: TLSError}
		default:
			return nil, "", ListError{Status: Network}
		}
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, "", ListError{Status: Authentication}
	case http.StatusForbidden:
		return nil, "", ListError{Status: Forbidden}
	default:
		return nil, "", ListError{Status: UnexpectedNamespaceStatus}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxNamespacePageSize+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, "", ListError{Status: Timeout}
		}
		return nil, "", ListError{Status: Network}
	}
	if len(data) > maxNamespacePageSize {
		return nil, "", ListError{Status: InvalidNamespaceList}
	}
	var body struct {
		Items []struct {
			Metadata struct{ Name string }
		}
		Metadata struct{ Continue string }
	}
	if json.Unmarshal(data, &body) != nil {
		return nil, "", ListError{Status: InvalidNamespaceList}
	}
	names := make([]string, 0, len(body.Items))
	for _, item := range body.Items {
		// 服务端属于外部输入；无法切换的名称直接丢弃，避免候选列表出现无效项。
		if ValidateNamespace(item.Metadata.Name) == nil {
			names = append(names, item.Metadata.Name)
		}
	}
	return names, body.Metadata.Continue, nil
}
