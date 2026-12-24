package kube

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"

	"k8s.io/client-go/tools/clientcmd"
	api "k8s.io/client-go/tools/clientcmd/api"
)

const MaxConfigBytes = 16 << 20

// ServerOrigin 仅返回协议、主机和端口，避免展示可能携带凭据的 API 路径。
func ServerOrigin(server string) string {
	u, err := url.Parse(server)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

type Details struct {
	Context, Cluster, User, Namespace, Server string
	Dependencies                              []string
	NamespaceImplicit                         bool
	RelativeReferences                        RelativeReferences `json:"-" yaml:"-"`
}

type Active struct {
	Config  *api.Config
	Details Details
	Sources []string
	Origins []string
}

func Parse(data []byte) (*api.Config, error) {
	config, err := clientcmd.Load(data)
	if err != nil || len(config.Contexts) == 0 {
		return nil, errors.New("invalid kubeconfig or no contexts (content omitted)")
	}
	return config, nil
}

func ReadFile(path string) ([]byte, error) {
	file, err := os.OpenFile(path, syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("cannot open file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("cannot read a regular file at the specified path")
	}
	return ReadLimited(file)
}

func ReadLimited(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxConfigBytes+1))
	if err != nil || len(data) > MaxConfigBytes {
		return nil, errors.New("cannot read file or file exceeds 16 MiB")
	}
	return data, nil
}

func Contexts(config *api.Config) []string {
	names := make([]string, 0, len(config.Contexts))
	for name := range config.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func Describe(config *api.Config, name string) (Details, error) {
	context := config.Contexts[name]
	if name == "" || context == nil {
		return Details{}, errors.New("current or selected context is missing")
	}
	cluster := config.Clusters[context.Cluster]
	if context.Cluster == "" || cluster == nil {
		return Details{}, errors.New("context has no valid cluster reference")
	}
	server, err := url.Parse(cluster.Server)
	if err != nil || (server.Scheme != "https" && server.Scheme != "http") || server.Hostname() == "" || server.User != nil {
		return Details{}, errors.New("cluster has an invalid HTTP(S) API Server URL")
	}
	server.RawQuery, server.Fragment, server.RawFragment, server.ForceQuery = "", "", "", false
	details := Details{Context: name, Cluster: context.Cluster, User: context.AuthInfo, Namespace: context.Namespace, Server: server.String()}
	if details.Namespace == "" {
		details.Namespace = "default"
		details.NamespaceImplicit = true
	}
	if context.AuthInfo != "" {
		auth := config.AuthInfos[context.AuthInfo]
		if auth == nil {
			return Details{}, errors.New("context has no valid user reference")
		}
		if auth.Exec != nil {
			details.Dependencies = append(details.Dependencies, "exec authentication program")
		}
		if auth.AuthProvider != nil {
			details.Dependencies = append(details.Dependencies, "auth-provider plugin")
		}
		if auth.TokenFile != "" {
			details.Dependencies = append(details.Dependencies, "external token file")
		}
		if auth.ClientCertificate != "" || auth.ClientKey != "" {
			details.Dependencies = append(details.Dependencies, "external client certificate/key")
		}
	}
	if cluster.CertificateAuthority != "" {
		details.Dependencies = append(details.Dependencies, "external certificate authority")
	}
	if cluster.ProxyURL != "" {
		details.Dependencies = append(details.Dependencies, "configured proxy")
	}
	return details, nil
}

// Single 生成可移植的单 context 配置，不执行源配置中的任何命令。
// readReference 按来源机器的路径解析文件引用。
func Single(config *api.Config, name string, readReference func(string) ([]byte, error), resolveExec func(string) (string, error)) ([]byte, Details, error) {
	if _, err := Describe(config, name); err != nil {
		return nil, Details{}, err
	}
	context := config.Contexts[name].DeepCopy()
	cluster := config.Clusters[context.Cluster].DeepCopy()
	single := api.NewConfig()
	single.CurrentContext = name
	single.Contexts[name] = context
	single.Clusters[context.Cluster] = cluster
	if cluster.InsecureSkipTLSVerify && (cluster.CertificateAuthority != "" || len(cluster.CertificateAuthorityData) > 0) {
		return nil, Details{}, errors.New("cluster cannot set both a certificate authority and insecure TLS")
	}
	if err := embed("certificate authority", &cluster.CertificateAuthority, &cluster.CertificateAuthorityData, readReference); err != nil {
		return nil, Details{}, err
	}
	if context.AuthInfo != "" {
		auth := config.AuthInfos[context.AuthInfo].DeepCopy()
		single.AuthInfos[context.AuthInfo] = auth
		if err := embed("client certificate", &auth.ClientCertificate, &auth.ClientCertificateData, readReference); err != nil {
			return nil, Details{}, err
		}
		if err := embed("client key", &auth.ClientKey, &auth.ClientKeyData, readReference); err != nil {
			return nil, Details{}, err
		}
		if (len(auth.ClientCertificateData) == 0) != (len(auth.ClientKeyData) == 0) {
			return nil, Details{}, errors.New("client certificate and key must both be present")
		}
		if auth.TokenFile != "" {
			token, err := readReference(auth.TokenFile)
			if err != nil || strings.TrimSpace(string(token)) == "" {
				return nil, Details{}, errors.New("cannot read referenced token file")
			}
			auth.Token, auth.TokenFile = strings.TrimSpace(string(token)), ""
		}
		if auth.Exec != nil {
			if auth.Exec.Command == "" {
				return nil, Details{}, errors.New("exec authentication command is empty")
			}
			command, err := resolveExec(auth.Exec.Command)
			if err != nil {
				return nil, Details{}, err
			}
			auth.Exec.Command = command
		}
	}
	details, err := Describe(single, name)
	if err != nil {
		return nil, Details{}, err
	}
	data, err := clientcmd.Write(*single)
	if err != nil || len(data) > MaxConfigBytes {
		return nil, Details{}, errors.New("cannot serialize standalone kubeconfig or it exceeds 16 MiB")
	}
	return data, details, nil
}

func embed(label string, path *string, data *[]byte, readReference func(string) ([]byte, error)) error {
	if *path == "" {
		return nil
	}
	if len(*data) > 0 {
		return fmt.Errorf("both a path and inline data are set for %s", label)
	}
	contents, err := readReference(*path)
	if err != nil || len(contents) == 0 {
		return fmt.Errorf("cannot read referenced %s", label)
	}
	*data, *path = contents, ""
	return nil
}

func Managed(data []byte) (Details, error) {
	return InspectManaged(data, "")
}

// InspectManaged 校验单 context 配置及其与目录记录的对应关系。
func InspectManaged(data []byte, expectedContext string) (Details, error) {
	_, details, err := ParseManaged(data, expectedContext)
	return details, err
}

type RelativeReferences uint8

const (
	NoRelativeReferences RelativeReferences = iota
	DirectoryRelative
	ParentRelative
)

func classifyReferences(refs []*string) RelativeReferences {
	kind := NoRelativeReferences
	for _, ref := range refs {
		if *ref != "" && !filepath.IsAbs(*ref) {
			// 只判断 client-go 拼接时是否会越出入口目录，不打开或改写引用。
			clean := filepath.Clean(*ref)
			if clean == ".." || strings.HasPrefix(clean, "../") {
				return ParentRelative
			}
			kind = DirectoryRelative
		}
	}
	return kind
}

func ParseManaged(data []byte, expectedContext string) (*api.Config, Details, error) {
	config, err := Parse(data)
	if err != nil {
		return nil, Details{}, err
	}
	details, err := Describe(config, config.CurrentContext)
	if err != nil {
		return nil, Details{}, err
	}
	expectedUsers := 0
	if details.User != "" {
		expectedUsers = 1
	}
	if len(config.Contexts) != 1 || len(config.Clusters) != 1 || len(config.AuthInfos) != expectedUsers {
		return nil, Details{}, errors.New("managed kubeconfig must have one context and only its references")
	}
	if expectedContext != "" && details.Context != expectedContext {
		return nil, Details{}, errors.New("managed kubeconfig context does not match its catalog entry")
	}
	refs := clientcmd.GetClusterFileReferences(config.Clusters[details.Cluster])
	if details.User != "" {
		refs = append(refs, clientcmd.GetAuthInfoFileReferences(config.AuthInfos[details.User])...)
	}
	details.RelativeReferences = classifyReferences(refs)
	return config, details, nil
}

// ParseManagedAt 按受管 YAML 的入口路径解析相对引用，不重新打开配置文件。
func ParseManagedAt(data []byte, expectedContext, path string) (*api.Config, error) {
	config, details, err := ParseManaged(data, expectedContext)
	if err != nil {
		return nil, err
	}
	if err := resolveManaged(config, details, []string{path, path, path}); err != nil {
		return nil, err
	}
	return config, nil
}

func resolveManaged(config *api.Config, details Details, origins []string) error {
	if len(origins) < 2 || origins[0] == "" || origins[1] == "" ||
		(details.User != "" && (len(origins) < 3 || origins[2] == "")) {
		return errors.New("missing managed kubeconfig origin")
	}
	config.Contexts[details.Context].LocationOfOrigin = origins[0]
	config.Clusters[details.Cluster].LocationOfOrigin = origins[1]
	if details.User != "" {
		config.AuthInfos[details.User].LocationOfOrigin = origins[2]
	}
	if err := clientcmd.ResolveLocalPaths(config); err != nil {
		return errors.New("cannot resolve managed kubeconfig references")
	}
	return nil
}

// MatchesManaged 仅核对实际使用的三类对象，忽略多文件合并带来的无关条目。
// 同一受管文件可有不同入口，各引用沿用加载时的来源目录。
func (a Active) MatchesManaged(data []byte) bool {
	config, d, err := ParseManaged(data, a.Config.CurrentContext)
	if err != nil || d.Cluster != a.Details.Cluster || d.User != a.Details.User {
		return false
	}
	if resolveManaged(config, d, a.Origins) != nil {
		return false
	}
	return reflect.DeepEqual(config.Contexts[d.Context], a.Config.Contexts[d.Context]) &&
		reflect.DeepEqual(config.Clusters[d.Cluster], a.Config.Clusters[d.Cluster]) &&
		(d.User == "" || reflect.DeepEqual(config.AuthInfos[d.User], a.Config.AuthInfos[d.User]))
}

type EffectiveLoader interface {
	Current(defaultPath, env string) (Active, error)
	CurrentBound(defaultPath, env string, targets map[string]string) (Active, error)
}

type effectiveLoader struct{}

func NewEffectiveLoader() EffectiveLoader { return effectiveLoader{} }

func (l effectiveLoader) Current(defaultPath, env string) (Active, error) {
	return l.CurrentBound(defaultPath, env, nil)
}

// CurrentBound 从已绑定的目标读取，保留入口路径作为相对引用的基准。
func (effectiveLoader) CurrentBound(defaultPath, env string, targets map[string]string) (Active, error) {
	paths := []string{defaultPath}
	if env != "" {
		paths = filepath.SplitList(env)
	}
	files := make([]string, len(paths))
	origins := make(map[string]string)
	for i, path := range paths {
		files[i] = path
		if target := targets[path]; target != "" {
			files[i] = target
			// 同一文件出现多次时，合并规则优先采用首个入口。
			if _, ok := origins[target]; !ok {
				origins[target] = path
			}
		}
	}
	rules := &clientcmd.ClientConfigLoadingRules{DoNotResolvePaths: len(origins) != 0}
	if env == "" {
		rules.ExplicitPath = files[0]
	} else {
		rules.Precedence = files
	}
	config, err := rules.Load()
	if err == nil && len(origins) != 0 {
		err = restoreOrigins(config, origins)
	}
	if err != nil {
		return Active{}, errors.New("cannot load effective kubeconfig (missing, unreadable or invalid; content omitted)")
	}
	details, err := Describe(config, config.CurrentContext)
	if err != nil {
		return Active{}, err
	}
	selected := []string{config.Contexts[details.Context].LocationOfOrigin, config.Clusters[details.Cluster].LocationOfOrigin}
	if details.User != "" {
		selected = append(selected, config.AuthInfos[details.User].LocationOfOrigin)
	}
	return Active{Config: config, Details: details, Sources: paths, Origins: selected}, nil
}

func restoreOrigins(config *api.Config, origins map[string]string) error {
	restore := func(path *string) {
		if source, ok := origins[*path]; ok {
			*path = source
		}
	}
	for _, ctx := range config.Contexts {
		restore(&ctx.LocationOfOrigin)
	}
	for _, cluster := range config.Clusters {
		restore(&cluster.LocationOfOrigin)
	}
	for _, user := range config.AuthInfos {
		restore(&user.LocationOfOrigin)
	}
	return clientcmd.ResolveLocalPaths(config)
}
