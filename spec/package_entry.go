package spec

import (
	"bytes"
	"encoding/json"
	"fmt"

	"go.yaml.in/yaml/v4"
)

// PackageEntry is the Go carrier for the CUE package union. Bare names and
// manager mappings keep their authored form; ManagedPackage is generated.
type PackageEntry struct {
	name    string
	managed *ManagedPackage
}

// Name returns the package locator shared by both arms.
func (p PackageEntry) Name() string {
	if p.managed != nil {
		return p.managed.Name
	}
	return p.name
}

// Managed returns the configured arm (nil for an unconfigured name).
func (p PackageEntry) Managed() *ManagedPackage { return p.managed }

func (p *PackageEntry) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	var next PackageEntry
	switch {
	case len(data) > 0 && data[0] == '"':
		if err := json.Unmarshal(data, &next.name); err != nil {
			return err
		}
	case len(data) > 0 && data[0] == '{':
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		dec.UseNumber()
		var value ManagedPackage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		next.managed = &value
	default:
		return fmt.Errorf("package entry must be a name or manager mapping")
	}
	if next.Name() == "" {
		return fmt.Errorf("package entry name is required")
	}
	*p = next
	return nil
}

func (p PackageEntry) MarshalJSON() ([]byte, error) {
	v, err := p.MarshalYAML()
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func (p *PackageEntry) UnmarshalYAML(node *yaml.Node) error {
	// Go types carry the authored form; CUE owns vocabulary and semantic checks.
	// Keep YAML's underlying scalar types rather than transcoding through JSON.
	var next PackageEntry
	switch {
	case node.Kind == yaml.ScalarNode && node.Tag == "!!str":
		next.name = node.Value
	case node.Kind == yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			switch node.Content[i].Value {
			case "name":
				if node.Content[i+1].Kind != yaml.ScalarNode || node.Content[i+1].Tag != "!!str" {
					return fmt.Errorf("package entry name must be a string")
				}
			case "config":
			default:
				return fmt.Errorf("unknown package entry field %q", node.Content[i].Value)
			}
		}
		var value ManagedPackage
		if err := node.Decode(&value); err != nil {
			return err
		}
		next.managed = &value
	default:
		return fmt.Errorf("package entry must be a name or manager mapping")
	}
	if next.Name() == "" {
		return fmt.Errorf("package entry name is required")
	}
	*p = next
	return nil
}

func (p PackageEntry) MarshalYAML() (any, error) {
	if p.Name() == "" {
		return nil, fmt.Errorf("package entry name is required")
	}
	if p.managed != nil {
		return p.managed, nil
	}
	return p.name, nil
}
