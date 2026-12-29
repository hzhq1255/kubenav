package kube

import (
	"net/http"
	"net/url"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	api "k8s.io/client-go/tools/clientcmd/api"
)

// apiClient 在创建客户端前拒绝外部认证，只返回安全的失败分类。
// 成功时调用方负责关闭空闲连接，并按各自语义控制请求总时限。
func apiClient(config *api.Config, limit time.Duration) (*http.Client, *url.URL, string) {
	if config == nil {
		return nil, nil, Invalid
	}
	details, err := Describe(config, config.CurrentContext)
	if err != nil {
		return nil, nil, Invalid
	}
	if auth := config.AuthInfos[details.User]; auth != nil && (auth.Exec != nil || auth.AuthProvider != nil) {
		return nil, nil, ExternalAuth
	}
	cfg, err := clientcmd.NewNonInteractiveClientConfig(*config, details.Context, &clientcmd.ConfigOverrides{}, nil).ClientConfig()
	if err != nil {
		return nil, nil, Invalid
	}
	cfg.Timeout = limit
	client, err := rest.HTTPClientFor(cfg)
	if err != nil {
		if isTLS(err) || len(cfg.CAData) > 0 || cfg.CAFile != "" || len(cfg.CertData) > 0 || cfg.CertFile != "" {
			return nil, nil, TLSError
		}
		return nil, nil, Invalid
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	base, err := url.Parse(cfg.Host)
	if err != nil {
		client.CloseIdleConnections()
		return nil, nil, Invalid
	}
	base.RawQuery, base.Fragment, base.RawFragment, base.ForceQuery = "", "", "", false
	return client, base, ""
}
