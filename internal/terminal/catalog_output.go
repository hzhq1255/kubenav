package terminal

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"sigs.k8s.io/yaml"
)

type catalogOutputFormat string

const (
	catalogOutputTable catalogOutputFormat = "table"
	catalogOutputJSON  catalogOutputFormat = "json"
	catalogOutputYAML  catalogOutputFormat = "yaml"
)

func parseCatalogOutput(value string) (catalogOutputFormat, error) {
	switch format := catalogOutputFormat(strings.ToLower(strings.TrimSpace(value))); format {
	case "", catalogOutputTable:
		return catalogOutputTable, nil
	case catalogOutputJSON, catalogOutputYAML:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported output format %q (choose table, json or yaml)", value)
	}
}

type catalogMachineEntry struct {
	ID                string               `json:"id" jsonschema_description:"Stable identifier of the managed entry."`
	Name              string               `json:"name" jsonschema_description:"Display name; multiple entries may share a name."`
	Context           string               `json:"context" jsonschema_description:"Kubeconfig context selected at import."`
	Group             string               `json:"group" jsonschema_description:"User-assigned group, or an empty string."`
	Tags              []string             `json:"tags" jsonschema_description:"User-assigned tags, empty when none are set."`
	Description       string               `json:"description" jsonschema_description:"User-supplied notes, or an empty string."`
	Server            string               `json:"server" jsonschema_description:"Configured API server URL, not a connectivity check."`
	Cluster           string               `json:"cluster" jsonschema_description:"Cluster referenced by the managed context."`
	User              string               `json:"user" jsonschema_description:"Kubeconfig user reference, not a verified identity."`
	Namespace         string               `json:"namespace" jsonschema_description:"Effective namespace, 'default' when unspecified, or an empty string if the configuration cannot be read."`
	NamespaceImplicit bool                 `json:"namespaceImplicit" jsonschema_description:"True when the default namespace is implicit rather than explicitly configured."`
	GlobalDefault     bool                 `json:"globalDefault" jsonschema_description:"Whether the global default points to this entry, independent of session overrides."`
	Status            string               `json:"status" jsonschema_description:"Service status used by the status filter. Invalid configuration takes precedence over stored history; this is not overall availability."`
	ConfigProblem     string               `json:"configProblem" jsonschema_description:"Current configuration error, or an empty string when valid."`
	ConfigPath        string               `json:"configPath" jsonschema_description:"Local path to the managed kubeconfig."`
	Source            catalogMachineSource `json:"source" jsonschema_description:"Original import location, not the managed copy."`
	Probe             catalogMachineProbe  `json:"probe" jsonschema_description:"Last saved service observation, not a live check."`
	Dependencies      []string             `json:"dependencies" jsonschema_description:"External dependencies such as authentication programs, certificate files or a configured proxy. Empty when none are known."`
}

type catalogMachineSource struct {
	Kind    string `json:"kind" jsonschema_description:"Import source type, such as file or ssh."`
	Locator string `json:"locator" jsonschema_description:"Local source path or SSH host."`
	Path    string `json:"path" jsonschema_description:"Remote source path for SSH, empty for local files."`
}

type catalogMachineProbe struct {
	Status  string `json:"status" jsonschema_description:"Last saved service status, empty if never probed."`
	Version string `json:"version" jsonschema_description:"Last observed Kubernetes version, empty if unknown."`
	Time    string `json:"time" jsonschema_description:"UTC time of the last saved probe in RFC3339Nano format, or an empty string if never probed."`
}

func writeCatalogMachine(out io.Writer, items []environment.Item, defaultID string, configPath func(string) string, format catalogOutputFormat) error {
	return writeMachine(out, catalogObjects(items, defaultID, configPath), format)
}

func catalogObjects(items []environment.Item, defaultID string, configPath func(string) string) []catalogMachineEntry {
	entries := make([]catalogMachineEntry, 0, len(items))
	for _, item := range items {
		problem := ""
		if item.ConfigProblem != nil {
			problem = item.ConfigProblem.Error()
		}
		probeTime := ""
		if !item.Probe.Time.IsZero() {
			probeTime = item.Probe.Time.UTC().Format(time.RFC3339Nano)
		}
		entries = append(entries, catalogMachineEntry{
			ID:                item.ID,
			Name:              item.Name,
			Context:           item.Context,
			Group:             item.Group,
			Tags:              nonNilStrings(item.Tags),
			Description:       item.Description,
			Server:            item.Server,
			Cluster:           item.Cluster,
			User:              item.User,
			Namespace:         item.Namespace,
			NamespaceImplicit: item.NamespaceImplicit,
			GlobalDefault:     interaction.CurrentMark(item.ID, defaultID) != "",
			Status:            item.Status(),
			ConfigProblem:     problem,
			ConfigPath:        configPath(item.ID),
			Source: catalogMachineSource{
				Kind:    item.Source.Kind,
				Locator: item.Source.Locator,
				Path:    item.Source.Path,
			},
			Probe: catalogMachineProbe{
				Status:  item.Probe.Status,
				Version: item.Probe.Version,
				Time:    probeTime,
			},
			Dependencies: nonNilStrings(item.Dependencies),
		})
	}
	return entries
}

func writeMachine(out io.Writer, entries any, format catalogOutputFormat) error {
	switch format {
	case catalogOutputJSON:
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		return encoder.Encode(entries)
	case catalogOutputYAML:
		data, err := yaml.Marshal(entries)
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		return err
	default:
		return fmt.Errorf("unsupported machine output format %q", format)
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
