package kube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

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
