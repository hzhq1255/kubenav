package protocol

import (
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type Probe = machineProbe

type machineProbe struct {
	ID             *string                    `json:"id" jsonschema:"nullable" jsonschema_description:"Managed entry ID, or null for external configurations and isolated copies."`
	Name           string                     `json:"name" jsonschema_description:"Display name of the probe target; not necessarily unique."`
	Service        machineProbeService        `json:"service" jsonschema_description:"API server availability determined by the version endpoint."`
	Authentication machineProbeAuthentication `json:"authentication" jsonschema_description:"SelfSubjectReview result, independent of service availability."`
	Success        bool                       `json:"success" jsonschema_description:"Service available without an explicit authentication failure. Does not prove identity, permissions or successful history persistence."`
}

type machineProbeService struct {
	Status  string `json:"status" jsonschema:"enum=available,enum=authenticationFailed,enum=externalAuthenticationRequired,enum=invalidServiceResponse,enum=unexpectedServiceStatus,enum=permissionDenied,enum=tlsError,enum=networkUnavailable,enum=timeout,enum=invalidConfig" jsonschema_description:"Outcome of the version request or configuration validation."`
	Version string `json:"version" jsonschema_description:"Kubernetes gitVersion, or an empty string if unavailable."`
}

type machineProbeAuthentication struct {
	Status   string                `json:"status" jsonschema:"enum=notChecked,enum=verified,enum=failed,enum=unverified,enum=unsupported,enum=invalidReviewResponse,enum=reviewServerError,enum=unexpectedReviewStatus,enum=permissionDenied,enum=tlsError,enum=networkUnavailable,enum=timeout,enum=invalidConfig" jsonschema_description:"Identity check outcome. HTTP 401 or an anonymous identity means failed; permission denied does not verify identity."`
	Attempts []machineProbeAttempt `json:"attempts" jsonschema_description:"Ordered identity review requests; empty when no request was attempted."`
}

type machineProbeAttempt struct {
	APIVersion string `json:"apiVersion" jsonschema:"enum=v1,enum=v1beta1,enum=v1alpha1" jsonschema_description:"SelfSubjectReview API version attempted."`
	HTTPStatus *int   `json:"httpStatus" jsonschema:"nullable" jsonschema_description:"HTTP status code, or null when no response was received."`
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

func ProjectProbe(name, id string, r kube.Result) Probe {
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
		Name: name, Service: machineProbeService{Status: probeStatusCodes[r.Status], Version: r.Version},
		Authentication: machineProbeAuthentication{Status: identity, Attempts: attempts},
		Success:        probe.FailureReason(r) == "",
	}
	if id != "" {
		item.ID = &id
	}
	return item
}
