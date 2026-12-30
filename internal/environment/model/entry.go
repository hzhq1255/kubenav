// Package model 定义 KubeNav 的受管上下文和目录规则，不依赖 kubeconfig 解析、存储或界面。
package model

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Source struct {
	Kind, Locator, Path string
}

// ProbeOutcome 是最近一次探测的整体结论。旧记录仅有服务状态，不能据此推断结论。
type ProbeOutcome uint8

const (
	ProbeUnknown ProbeOutcome = iota
	ProbeFailed
	ProbePassed
)

type Probe struct {
	Time            time.Time
	Status, Version string
	Outcome         ProbeOutcome
}

type Entry struct {
	ID, Digest, Context, Name, Group, Description string
	Tags                                          []string
	Source                                        Source
	Probe                                         Probe
}

type Metadata struct {
	Name, Group, Description string
	Tags                     []string
}

func (e Entry) Metadata() Metadata {
	return Metadata{e.Name, e.Group, e.Description, slices.Clone(e.Tags)}
}

func (m Metadata) Validate() error {
	if strings.TrimSpace(m.Name) == "" {
		return ErrEmptyName
	}
	return nil
}

func (e *Entry) SetMetadata(m Metadata) {
	e.Name, e.Group, e.Description = m.Name, m.Group, m.Description
	e.Tags = slices.Clone(m.Tags)
}

func (e Entry) SameMetadata(other Entry) bool {
	return e.Name == other.Name && e.Group == other.Group && e.Description == other.Description &&
		slices.Equal(e.Tags, other.Tags)
}

// AdoptConfig 接管已校验的外部修改，保留服务历史，旧配置的整体结论失效。
func (e *Entry) AdoptConfig(digest string) {
	e.Digest = digest
	e.Probe.Outcome = ProbeUnknown
}

func (e *Entry) ReplaceConfig(digest string) {
	e.Digest = digest
	e.Probe = Probe{}
}

var (
	ErrIdentity     = errors.New("invalid entry ID or digest")
	ErrRequired     = errors.New("entry context and name are required")
	ErrMetadata     = errors.New("invalid library metadata")
	ErrTag          = errors.New("invalid library tag")
	ErrProbeOutcome = errors.New("invalid library probe outcome")
	ErrProbeTime    = errors.New("invalid library probe time")
)

// Validate 校验目录记录。纯空白的旧名称仍可读取；新增或编辑时校验更严格。
func (e Entry) Validate() error {
	if !ValidID(e.ID) || !ValidDigest(e.Digest) {
		return ErrIdentity
	}
	if e.Context == "" || e.Name == "" {
		return ErrRequired
	}
	for _, value := range []string{e.Context, e.Name, e.Group, e.Description, e.Source.Kind, e.Source.Locator,
		e.Source.Path, e.Probe.Status, e.Probe.Version} {
		if !validText(value) {
			return ErrMetadata
		}
	}
	for _, tag := range e.Tags {
		if !validText(tag) {
			return ErrTag
		}
	}
	if e.Probe.Outcome > ProbePassed {
		return ErrProbeOutcome
	}
	if year := e.Probe.Time.UTC().Year(); !e.Probe.Time.IsZero() && (year < 0 || year > 9999) {
		return ErrProbeTime
	}
	return nil
}

func validText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func ValidID(value string) bool     { return validHex(value, 32) }
func ValidDigest(value string) bool { return validHex(value, 64) }

func validHex(value string, size int) bool {
	if len(value) != size {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
