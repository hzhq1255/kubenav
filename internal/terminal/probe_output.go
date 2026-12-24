package terminal

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type machineProbe struct {
	ID             *string                    `json:"id"`
	Name           string                     `json:"name"`
	Service        machineProbeService        `json:"service"`
	Authentication machineProbeAuthentication `json:"authentication"`
	Success        bool                       `json:"success"`
}

type machineProbeService struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

type machineProbeAuthentication struct {
	Status   string                `json:"status"`
	Attempts []machineProbeAttempt `json:"attempts"`
}

type machineProbeAttempt struct {
	APIVersion string `json:"apiVersion"`
	HTTPStatus *int   `json:"httpStatus"`
}

var probeStatusCodes = map[string]string{
	kube.Forbidden: "permissionDenied", kube.TLSError: "tlsError", kube.Network: "networkUnavailable",
	kube.Timeout: "timeout", kube.Invalid: "invalidConfig",
	kube.Available: "available", kube.Authentication: "authenticationFailed", kube.ExternalAuth: "externalAuthenticationRequired",
	kube.InvalidServiceResponse: "invalidServiceResponse", kube.UnexpectedServiceStatus: "unexpectedServiceStatus",
	"": "notChecked", kube.Verified: "verified", kube.Unverified: "unverified", kube.UnsupportedReview: "unsupported",
	kube.InvalidReviewResponse: "invalidReviewResponse", kube.ReviewServerError: "reviewServerError",
	kube.UnexpectedReviewStatus: "unexpectedReviewStatus",
}

func probeObject(row probeRow) machineProbe {
	r := row.result
	identity := probeStatusCodes[r.Identity]
	if r.Identity == kube.Authentication {
		identity = "failed"
	}
	attempts := make([]machineProbeAttempt, len(r.ReviewAttempts))
	for i, attempt := range r.ReviewAttempts {
		attempts[i].APIVersion = attempt.Version
		if attempt.HTTPStatus != 0 {
			attempts[i].HTTPStatus = &attempt.HTTPStatus
		}
	}
	item := machineProbe{
		Name: row.name, Service: machineProbeService{Status: probeStatusCodes[r.Status], Version: r.Version},
		Authentication: machineProbeAuthentication{Status: identity, Attempts: attempts},
		Success:        probe.FailureReason(r) == "",
	}
	if row.id != "" {
		item.ID = &row.id
	}
	return item
}

type probeDiagnostics []string

func (d probeDiagnostics) Error() string { return strings.Join(d, "\n") }

// 一个目标未能读取时不虚构结果。历史保存失败不改变已经取得的探测结论。
func (a app) writeMachineProbes(rows []probeRow, format catalogOutputFormat) error {
	items := make([]machineProbe, 0, len(rows))
	var failures probeDiagnostics
	for _, row := range rows {
		failure := row.err
		if row.result.Status != "" {
			items = append(items, probeObject(row))
			if failure == nil {
				failure = a.probeResultError(row.result)
			}
		}
		if failure != nil {
			message := failure.Error()
			if row.id != "" {
				message = row.id + ": " + message
			}
			failures = append(failures, message)
		}
	}
	if len(items) != 0 {
		if err := writeMachine(a.out, items, format); err != nil {
			return err
		}
	}
	if len(failures) != 0 {
		return failures
	}
	return nil
}
