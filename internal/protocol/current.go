package protocol

import (
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type Current = currentMachineOutput
type EntryRef = entryRef

// 字段按 v0.4.5 的 JSON 键顺序声明，两个条目引用为空时仍输出 null。
type currentMachineOutput struct {
	ConfigPaths   []string                `json:"configPaths" yaml:"configPaths" jsonschema_description:"Kubeconfig paths in loading precedence order, including the actual copy path for an isolated session or run."`
	Effective     currentMachineEffective `json:"effective" yaml:"effective" jsonschema_description:"Values read from the effective kubeconfig, including temporary changes to an isolated copy."`
	Entry         *entryRef               `json:"entry" yaml:"entry" jsonschema:"nullable" jsonschema_description:"Managed entry associated with the effective configuration, or null if no unique entry can be identified."`
	GlobalDefault *entryRef               `json:"globalDefault" yaml:"globalDefault" jsonschema:"nullable" jsonschema_description:"Managed entry selected by the global default, or null if unset or unmanaged. It may differ from the effective entry."`
	Scope         string                  `json:"scope" yaml:"scope" jsonschema:"enum=global,enum=session,enum=run,enum=environment" jsonschema_description:"How the process selects its configuration: global default, isolated shell session, single command run, or explicit KUBECONFIG. An explicit path can still select a managed entry."`
}

type currentMachineEffective struct {
	Cluster           string `json:"cluster" yaml:"cluster" jsonschema_description:"Cluster name referenced by the effective context."`
	Context           string `json:"context" yaml:"context" jsonschema_description:"Current context name in the effective kubeconfig."`
	Namespace         string `json:"namespace" yaml:"namespace" jsonschema_description:"Effective namespace, or 'default' when unspecified."`
	NamespaceImplicit bool   `json:"namespaceImplicit" yaml:"namespaceImplicit" jsonschema_description:"True when the context leaves the namespace unspecified. An explicit 'default' yields false."`
	Server            string `json:"server" yaml:"server" jsonschema_description:"API server URL configured for the effective cluster."`
	User              string `json:"user" yaml:"user" jsonschema_description:"Kubeconfig user reference, or an empty string if absent. This does not verify the authenticated identity."`
}

type entryRef struct {
	ID   string `json:"id" yaml:"id" jsonschema_description:"Stable identifier of the managed entry."`
	Name string `json:"name" yaml:"name" jsonschema_description:"Display name of the managed entry. Names may be shared by multiple entries."`
}

func ProjectCurrent(cur activation.Current) currentMachineOutput {
	ref := func(entry *model.Entry) *entryRef {
		if entry == nil {
			return nil
		}
		return &entryRef{ID: entry.ID, Name: entry.Name}
	}
	d := cur.Details
	return currentMachineOutput{
		ConfigPaths: cur.Sources,
		Effective: currentMachineEffective{
			Cluster: d.Cluster, Context: d.Context,
			Namespace: d.Namespace, NamespaceImplicit: d.NamespaceImplicit,
			Server: d.Server, User: d.User,
		},
		Entry:         ref(cur.Managed),
		GlobalDefault: ref(cur.Global),
		Scope:         cur.Scope,
	}
}
