package terminal

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/commands/directory"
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
	ID                string               `json:"id"`
	Name              string               `json:"name"`
	Context           string               `json:"context"`
	Group             string               `json:"group"`
	Tags              []string             `json:"tags"`
	Description       string               `json:"description"`
	Server            string               `json:"server"`
	Cluster           string               `json:"cluster"`
	User              string               `json:"user"`
	Namespace         string               `json:"namespace"`
	NamespaceImplicit bool                 `json:"namespaceImplicit"`
	GlobalDefault     bool                 `json:"globalDefault"`
	Status            string               `json:"status"`
	ConfigProblem     string               `json:"configProblem"`
	ConfigPath        string               `json:"configPath"`
	Source            catalogMachineSource `json:"source"`
	Probe             catalogMachineProbe  `json:"probe"`
	Dependencies      []string             `json:"dependencies"`
}

type catalogMachineSource struct {
	Kind    string `json:"kind"`
	Locator string `json:"locator"`
	Path    string `json:"path"`
}

type catalogMachineProbe struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Time    string `json:"time"`
}

func writeCatalogMachine(out io.Writer, items []directory.Item, defaultID string, configPath func(string) string, format catalogOutputFormat) error {
	return writeMachine(out, catalogObjects(items, defaultID, configPath), format)
}

func catalogObjects(items []directory.Item, defaultID string, configPath func(string) string) []catalogMachineEntry {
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
			GlobalDefault:     currentMark(item.ID, defaultID) != "",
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
