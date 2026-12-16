// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v3"
)

// FormatVersion is the version of the file format.
const FormatVersion = 1

// MaxFileSize bounds a content file.
const MaxFileSize = 1 << 20

// ItemFile is the YAML form of a content item. The definition is the stored
// JSON definition with references to models and data sources by name.
type ItemFile struct {
	Version     int       `yaml:"version"`
	Kind        string    `yaml:"kind"`
	ID          uuid.UUID `yaml:"id"`
	Name        string    `yaml:"name"`
	Description string    `yaml:"description,omitempty"`
	Definition  any       `yaml:"definition"`
}

// CollectionFile is the YAML form of a collection (collection.yaml in its
// directory). The directory name is only a readable slug of the name.
type CollectionFile struct {
	Version     int    `yaml:"version"`
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
}

// MarshalItem renders an item file.
func MarshalItem(f ItemFile) ([]byte, error) {
	f.Version = FormatVersion
	return marshal(f)
}

// MarshalCollection renders a collection file.
func MarshalCollection(f CollectionFile) ([]byte, error) {
	f.Version = FormatVersion
	return marshal(f)
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseItem parses an item file strictly: unknown fields are errors, so a
// typo is not silently dropped.
func ParseItem(data []byte) (ItemFile, error) {
	var raw struct {
		Version     int       `yaml:"version"`
		Kind        string    `yaml:"kind"`
		ID          uuid.UUID `yaml:"id"`
		Name        string    `yaml:"name"`
		Description string    `yaml:"description"`
		Definition  yaml.Node `yaml:"definition"`
	}
	if err := decodeStrict(data, &raw); err != nil {
		return ItemFile{}, err
	}
	if raw.Version != FormatVersion {
		return ItemFile{}, fmt.Errorf("unsupported version %d (expected %d)", raw.Version, FormatVersion)
	}
	if raw.ID == uuid.Nil {
		return ItemFile{}, errors.New("id is required")
	}
	if raw.Kind == "" || raw.Name == "" {
		return ItemFile{}, errors.New("kind and name are required")
	}
	def, err := nodeToJSONValue(&raw.Definition)
	if err != nil {
		return ItemFile{}, fmt.Errorf("definition: %w", err)
	}
	if _, ok := def.(map[string]any); !ok {
		return ItemFile{}, errors.New("definition must be a mapping")
	}
	return ItemFile{Version: raw.Version, Kind: raw.Kind, ID: raw.ID, Name: raw.Name, Description: raw.Description, Definition: def}, nil
}

// ParseCollection parses a collection file.
func ParseCollection(data []byte) (CollectionFile, error) {
	var f CollectionFile
	if err := decodeStrict(data, &f); err != nil {
		return f, err
	}
	if f.Version != FormatVersion {
		return f, fmt.Errorf("unsupported version %d (expected %d)", f.Version, FormatVersion)
	}
	if f.Name == "" {
		return f, errors.New("name is required")
	}
	return f, nil
}

func decodeStrict(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

// nodeToJSONValue converts YAML to values encoding/json can store. Scalars
// that YAML would read as timestamps stay strings, since a definition is
// JSON and has none.
func nodeToJSONValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) != 1 {
			return nil, errors.New("empty document")
		}
		return nodeToJSONValue(n.Content[0])
	case yaml.AliasNode:
		return nodeToJSONValue(n.Alias)
	case yaml.MappingNode:
		m := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode {
				return nil, errors.New("keys must be strings")
			}
			if _, dup := m[k.Value]; dup {
				return nil, fmt.Errorf("duplicate key %q", k.Value)
			}
			v, err := nodeToJSONValue(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			m[k.Value] = v
		}
		return m, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := nodeToJSONValue(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!timestamp", "!!str", "!!binary":
			return n.Value, nil
		case "!!null":
			return nil, nil
		}
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		if f, ok := v.(float64); ok && (math.IsInf(f, 0) || math.IsNaN(f)) {
			return nil, errors.New("infinite and NaN numbers are not allowed")
		}
		return v, nil
	}
	return nil, errors.New("unsupported YAML node")
}

// jsonToValue decodes stored JSON into plain values, keeping numbers exact:
// integers become int64 and the rest float64, so YAML renders them as
// numbers.
func jsonToValue(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return convertNumbers(v), nil
}

func convertNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(x.String(), 10, 64); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case map[string]any:
		for k, e := range x {
			x[k] = convertNumbers(e)
		}
	case []any:
		for i, e := range x {
			x[i] = convertNumbers(e)
		}
	}
	return v
}
