package kube

import "errors"

var (
	errInvalidConfig     = errors.New("invalid kubeconfig or no contexts (content omitted)")
	errOpenFile          = errors.New("cannot open file")
	errRegularFile       = errors.New("cannot read a regular file at the specified path")
	errFileSize          = errors.New("cannot read file or file exceeds 16 MiB")
	errMissingContext    = errors.New("current or selected context is missing")
	errMissingCluster    = errors.New("context has no valid cluster reference")
	errServerURL         = errors.New("cluster has an invalid HTTP(S) API Server URL")
	errMissingUser       = errors.New("context has no valid user reference")
	errInsecureCA        = errors.New("cluster cannot set both a certificate authority and insecure TLS")
	errCertificatePair   = errors.New("client certificate and key must both be present")
	errReadToken         = errors.New("cannot read referenced token file")
	errEmptyExec         = errors.New("exec authentication command is empty")
	errSerializeConfig   = errors.New("cannot serialize standalone kubeconfig or it exceeds 16 MiB")
	errManagedReferences = errors.New("managed kubeconfig must have one context and only its references")
	errManagedContext    = errors.New("managed kubeconfig context does not match its catalog entry")
	errMissingOrigin     = errors.New("missing managed kubeconfig origin")
	errResolveReferences = errors.New("cannot resolve managed kubeconfig references")
	errEffectiveConfig   = errors.New("cannot load effective kubeconfig (missing, unreadable or invalid; content omitted)")
)

// ConfigError 仅识别本包定义的固定原因，不采用下游错误的文本。
func ConfigError(err error) error {
	switch err {
	case ErrCAConflict, ErrCertConflict, ErrKeyConflict, ErrCARead, ErrCertRead, ErrKeyRead,
		errInvalidConfig,
		errOpenFile,
		errRegularFile,
		errFileSize,
		errMissingContext,
		errMissingCluster,
		errServerURL,
		errMissingUser,
		errInsecureCA,
		errCertificatePair,
		errReadToken,
		errEmptyExec,
		errSerializeConfig,
		errManagedReferences,
		errManagedContext,
		errMissingOrigin,
		errResolveReferences,
		errEffectiveConfig:
		return err
	}
	return nil
}
