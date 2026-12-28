package kube

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	api "k8s.io/client-go/tools/clientcmd/api"
)

const probeTestIdentity = `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"test-user"}}}`

func TestProbeRejectsMissingConfig(t *testing.T) {
	got := NewProber().Probe(t.Context(), nil, time.Second)
	if got.Status != Invalid || got.Identity != "" || len(got.ReviewAttempts) != 0 {
		t.Fatalf("缺少配置时不应发出探测请求: %+v", got)
	}
}

func TestProbeAndNamespaceClientFailures(t *testing.T) {
	for _, tc := range []struct {
		name, want string
	}{
		{"missing context", Invalid},
		{"invalid CA", TLSError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse([]byte(testProbeConfig("https://127.0.0.1:1")))
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "missing context" {
				cfg.CurrentContext = "absent"
			} else {
				cfg.Clusters["test"].CertificateAuthorityData = []byte("invalid-test-ca")
			}
			got := NewProber().Probe(t.Context(), cfg, time.Second)
			if got.Status != tc.want || got.Identity != "" || len(got.ReviewAttempts) != 0 {
				t.Fatalf("客户端初始化失败后探测结果错误: %+v", got)
			}
			names, err := ListNamespaces(t.Context(), cfg, time.Second)
			var failure ListError
			if len(names) != 0 || !errors.As(err, &failure) || failure.Status != tc.want {
				t.Fatalf("命名空间错误分类与探测不一致: %v", err)
			}
		})
	}
}

func TestProbeClassifiesIdentityWithoutAffectingAvailability(t *testing.T) {
	const identity = probeTestIdentity
	for _, tc := range []struct {
		name, want        string
		code, beta, alpha int
		response          string
	}{
		{name: "created", want: Verified, code: 201, response: identity},
		{name: "ok", want: Verified, code: 200, response: identity},
		{name: "anonymous", want: Authentication, code: 201, response: strings.Replace(identity, "test-user", "system:anonymous", 1)},
		{name: "authentication", want: Authentication, code: 401},
		{name: "permission", want: Forbidden, code: 403},
		{name: "fallback after not found", want: Verified, code: 404, beta: 201, response: identity},
		{name: "fallback after method not allowed", want: Verified, code: 405, beta: 200, response: identity},
		{name: "fallback after gone", want: Verified, code: 410, beta: 201, response: identity},
		{name: "fallback to alpha", want: Verified, code: 404, beta: 405, alpha: 201, response: identity},
		{name: "all three endpoints unavailable", want: UnsupportedReview, code: 404, beta: 410, alpha: 405},
		{name: "beta authentication failure", want: Authentication, code: 404, beta: 401},
		{name: "beta permission denied", want: Forbidden, code: 404, beta: 403},
		{name: "beta server error", want: ReviewServerError, code: 404, beta: 503},
		{name: "alpha authentication failure", want: Authentication, code: 404, beta: 404, alpha: 401},
		{name: "missing identity", want: InvalidReviewResponse, code: 200, response: `{"kind":"SelfSubjectReview"}`},
		{name: "wrong review kind", want: InvalidReviewResponse, code: 201, response: strings.Replace(identity, "SelfSubjectReview", "Status", 1)},
		{name: "malformed response", want: InvalidReviewResponse, code: 201, response: `{"not-json":`},
		{name: "trailing data", want: InvalidReviewResponse, code: 200, response: identity + `{}`},
		{name: "oversized response", want: InvalidReviewResponse, code: 200, response: identity + strings.Repeat(" ", 256<<10)},
		{name: "no content", want: InvalidReviewResponse, code: 204},
		{name: "server error", want: ReviewServerError, code: 500},
		{name: "gateway error", want: ReviewServerError, code: 503},
		{name: "redirect", want: UnexpectedReviewStatus, code: 307},
		{name: "unexpected client error", want: UnexpectedReviewStatus, code: 429},
		{name: "connection closed without response", want: Network},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var v1Requests, betaRequests, alphaRequests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-only" {
					t.Error("test kubeconfig bearer token was not used")
				}
				var apiVersion string
				var code int
				switch r.Method + " " + r.URL.Path {
				case "GET /prefix/version":
					fmt.Fprint(w, `{"gitVersion":"v1.33.7-test"}`)
					return
				case "POST /prefix/apis/authentication.k8s.io/v1/selfsubjectreviews":
					v1Requests.Add(1)
					apiVersion, code = "authentication.k8s.io/v1", tc.code
				case "POST /prefix/apis/authentication.k8s.io/v1beta1/selfsubjectreviews":
					if v1Requests.Load() != 1 || tc.beta == 0 {
						t.Error("unexpected request to the beta endpoint")
						w.WriteHeader(404)
						return
					}
					betaRequests.Add(1)
					apiVersion, code = "authentication.k8s.io/v1beta1", tc.beta
				case "POST /prefix/apis/authentication.k8s.io/v1alpha1/selfsubjectreviews":
					if betaRequests.Load() != 1 || tc.alpha == 0 {
						t.Error("unexpected request to the alpha endpoint")
						w.WriteHeader(404)
						return
					}
					alphaRequests.Add(1)
					apiVersion, code = "authentication.k8s.io/v1alpha1", tc.alpha
				default:
					t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(404)
					return
				}
				body, err := io.ReadAll(r.Body)
				want := fmt.Sprintf(`{"apiVersion":%q,"kind":"SelfSubjectReview"}`, apiVersion)
				if err != nil || string(body) != want || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected identity review payload or content type")
				}
				if code == 0 {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Errorf("hijack test connection: %v", err)
						return
					}
					conn.Close()
					return
				}
				if code == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/redirect-must-not-be-followed")
				}
				w.WriteHeader(code)
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			config := trustedProbeConfig(t, server, "/prefix")
			got := NewProber().Probe(context.Background(), config, time.Second)
			if got.Status != Available || got.Identity != tc.want || got.Version != "v1.33.7-test" {
				t.Fatalf("probe %+v; want available with identity %s and independent version", got, tc.want)
			}
			wantAttempts := []ReviewAttempt{{Version: "v1", HTTPStatus: tc.code}}
			var wantBetaRequests, wantAlphaRequests int32
			if tc.beta != 0 {
				wantBetaRequests = 1
				wantAttempts = append(wantAttempts, ReviewAttempt{Version: "v1beta1", HTTPStatus: tc.beta})
			}
			if tc.alpha != 0 {
				wantAlphaRequests = 1
				wantAttempts = append(wantAttempts, ReviewAttempt{Version: "v1alpha1", HTTPStatus: tc.alpha})
			}
			if !slices.Equal(got.ReviewAttempts, wantAttempts) {
				t.Errorf("review attempts = %+v; want %+v", got.ReviewAttempts, wantAttempts)
			}
			if v1Requests.Load() != 1 || betaRequests.Load() != wantBetaRequests || alphaRequests.Load() != wantAlphaRequests {
				t.Fatalf("review requests: v1=%d, v1beta1=%d, v1alpha1=%d; want 1, %d, %d",
					v1Requests.Load(), betaRequests.Load(), alphaRequests.Load(), wantBetaRequests, wantAlphaRequests)
			}
		})
	}
}

func TestProbeAvailabilityComesFromVersionEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		code             int
	}{
		{"authentication", "", Authentication, http.StatusUnauthorized},
		{"permission", "", Forbidden, http.StatusForbidden},
		{"server error", "", UnexpectedServiceStatus, http.StatusInternalServerError},
		{"redirect", "", UnexpectedServiceStatus, http.StatusFound},
		{"non-200 success", `{"gitVersion":"v1.33.7"}`, UnexpectedServiceStatus, http.StatusCreated},
		{"invalid version", `{"gitVersion":"1.33"}`, InvalidServiceResponse, http.StatusOK},
		{"malformed body", `{"gitVersion":`, InvalidServiceResponse, http.StatusOK},
		{"empty body", "", InvalidServiceResponse, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reviewRequests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /version":
					if tc.code == http.StatusFound {
						w.Header().Set("Location", "/redirect-must-not-be-followed")
					}
					w.WriteHeader(tc.code)
					fmt.Fprint(w, tc.body)
				case "POST /apis/authentication.k8s.io/v1/selfsubjectreviews":
					reviewRequests.Add(1)
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, probeTestIdentity)
				default:
					t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			config := trustedProbeConfig(t, server, "")
			got := NewProber().Probe(context.Background(), config, time.Second)
			wantAttempts := []ReviewAttempt{{Version: "v1", HTTPStatus: http.StatusCreated}}
			if got.Status != tc.want || got.Version != "" || got.Identity != Verified ||
				reviewRequests.Load() != 1 || !slices.Equal(got.ReviewAttempts, wantAttempts) {
				t.Fatalf("probe %+v, review requests %d; want status %s with identity %s and attempts %+v",
					got, reviewRequests.Load(), tc.want, Verified, wantAttempts)
			}
		})
	}
}

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	return f(req)
}

type probeResponseBody struct {
	io.Reader
	onClose func()
}

func (b probeResponseBody) Close() error {
	b.onClose()
	return nil
}

func TestProbeKeepsParsedResponsesOnLateCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var closed atomic.Int32
	client := &http.Client{Transport: probeTransport(func(req *http.Request) (*http.Response, error) {
		data := probeTestIdentity
		if req.Method == http.MethodGet {
			data = `{"gitVersion":"v1.33.7"}`
		}
		body := probeResponseBody{strings.NewReader(data), func() {
			// 两个端点都已解析响应，最后一个返回前取消父上下文。
			if closed.Add(1) == 2 {
				cancel()
			}
		}}
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}
	got := probeEndpoints(ctx, client, &url.URL{Scheme: "https", Host: "example.invalid"}, time.Second)
	if ctx.Err() != context.Canceled || got.Status != Available || got.Version != "v1.33.7" ||
		got.Identity != Verified || !slices.Equal(got.ReviewAttempts, []ReviewAttempt{{Version: "v1", HTTPStatus: 200}}) {
		t.Fatalf("late cancellation: result=%+v err=%v", got, ctx.Err())
	}
}

type interruptedBody struct{ cancel context.CancelFunc }

func (b interruptedBody) Read([]byte) (int, error) {
	b.cancel()
	return 0, context.Canceled
}

func TestProbeParentCancellationAtEachIOBoundary(t *testing.T) {
	base := &url.URL{Scheme: "https", Host: "example.invalid"}
	for _, endpoint := range []string{"version", "identity"} {
		for _, stage := range []string{"request", "body"} {
			t.Run(endpoint+"/"+stage, func(t *testing.T) {
				parent, cancel := context.WithCancel(t.Context())
				defer cancel()
				ctx, stop := context.WithTimeoutCause(parent, time.Second, errProbeTimeout)
				defer stop()
				client := &http.Client{Transport: probeTransport(func(*http.Request) (*http.Response, error) {
					if stage == "request" {
						cancel()
						return nil, context.Canceled
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(interruptedBody{cancel})}, nil
				})}
				var status string
				if endpoint == "version" {
					status = probeVersion(ctx, client, base.JoinPath("version").String()).status
				} else {
					status, _ = probeIdentity(ctx, client, base, "v1")
				}
				if parent.Err() != context.Canceled || status != "" {
					t.Fatalf("interrupted endpoint: status=%q err=%v", status, parent.Err())
				}
			})
		}
	}
}

func TestProbeParentCanceledDuringRequestHasNoResult(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		cancel()
		// 在探测返回前不结束处理，否则隐式的空 200 响应可能先于取消到达。
		<-release
	}))
	defer server.Close()
	defer close(release)
	config, err := Parse([]byte(testProbeConfig(server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	got := NewProber().Probe(ctx, config, 5*time.Second)
	if ctx.Err() != context.Canceled || got.Status != "" || got.Version != "" || got.Identity != "" || got.ReviewAttempts != nil {
		t.Fatalf("canceled request returned %+v, err=%v", got, ctx.Err())
	}
}

func TestProbeFallbackSharesDeadline(t *testing.T) {
	const limit = 2 * time.Second
	var alphaRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var code int
		switch r.Method + " " + r.URL.Path {
		case "GET /version":
			fmt.Fprint(w, `{"gitVersion":"v1.33.7"}`)
			return
		case "POST /apis/authentication.k8s.io/v1/selfsubjectreviews",
			"POST /apis/authentication.k8s.io/v1beta1/selfsubjectreviews":
			code = http.StatusNotFound
		case "POST /apis/authentication.k8s.io/v1alpha1/selfsubjectreviews":
			alphaRequests.Add(1)
			code = http.StatusCreated
		default:
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// 前两个请求能在总时限内完成，第三个请求会用尽剩余时间。
		select {
		case <-r.Context().Done():
		case <-time.After(limit * 2 / 5):
			w.WriteHeader(code)
			fmt.Fprint(w, probeTestIdentity)
		}
	}))
	defer server.Close()
	config := trustedProbeConfig(t, server, "")
	got := NewProber().Probe(context.Background(), config, limit)
	wantAttempts := []ReviewAttempt{
		{Version: "v1", HTTPStatus: http.StatusNotFound},
		{Version: "v1beta1", HTTPStatus: http.StatusNotFound},
		{Version: "v1alpha1", HTTPStatus: 0},
	}
	if got.Status != Available || got.Identity != Timeout || got.Version != "v1.33.7" || alphaRequests.Load() != 1 || !slices.Equal(got.ReviewAttempts, wantAttempts) {
		t.Fatalf("probe %+v, alpha requests %d; want available with identity timeout after attempts %+v", got, alphaRequests.Load(), wantAttempts)
	}
}

func TestProbeReportsAvailabilityOverPlainHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credentials were sent over plain HTTP")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /version":
			fmt.Fprint(w, `{"gitVersion":"v1.33.7"}`)
		case "POST /apis/authentication.k8s.io/v1/selfsubjectreviews":
			fmt.Fprint(w, probeTestIdentity)
		default:
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	config, err := Parse([]byte(testProbeConfig(server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewProber().Probe(context.Background(), config, time.Second); got.Status != Available || got.Identity != Verified || got.Version != "v1.33.7" {
		t.Fatalf("probe %+v; want available with verified identity", got)
	}
}

func TestProbeTransportFailuresAndNoExec(t *testing.T) {
	tls := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("untrusted TLS certificate was accepted")
	}))
	tls.Config.ErrorLog = log.New(io.Discard, "", 0)
	tls.StartTLS()
	defer tls.Close()
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer slow.Close()
	defer close(release)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "http://" + listener.Addr().String()
	listener.Close()
	for _, tc := range []struct {
		name, url, want string
		limit           time.Duration
	}{
		{"TLS", tls.URL, TLSError, time.Second},
		{"timeout", slow.URL, Timeout, 150 * time.Millisecond},
		{"connection refused", refused, Network, time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, err := Parse([]byte(testProbeConfig(tc.url)))
			if err != nil {
				t.Fatal(err)
			}
			got := NewProber().Probe(context.Background(), config, tc.limit)
			if got.Status != tc.want || got.Identity != tc.want || got.Version != "" {
				t.Fatalf("probe %+v; want status and identity %s without version", got, tc.want)
			}
		})
	}
	data := strings.Replace(testProbeConfig(refused), "user: {token: test-only}", `user:
    exec:
      apiVersion: client.authentication.k8s.io/v1
      interactiveMode: Never
      command: test-command-must-not-run`, 1)
	config, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewProber().Probe(context.Background(), config, time.Second); got.Status != ExternalAuth || got.Identity != "" || got.Version != "" || len(got.ReviewAttempts) != 0 {
		t.Fatalf("exec was not gated: %+v", got)
	}
}

func trustedProbeConfig(t *testing.T, server *httptest.Server, path string) *api.Config {
	t.Helper()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	input := strings.Replace(testProbeConfig(server.URL+path), "}\nusers:", ", certificate-authority-data: "+ca+"}\nusers:", 1)
	config, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func testProbeConfig(server string) string {
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: test
clusters:
- name: test
  cluster: {server: %q}
users:
- name: test
  user: {token: test-only}
contexts:
- name: test
  context: {cluster: test, user: test}
`, server)
}
