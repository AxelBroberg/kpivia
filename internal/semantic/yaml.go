// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MaxFileSize is the largest model file the loader reads.
const MaxFileSize = 4 << 20

// ParseYAML decodes one YAML document into a project. Unknown fields are
// errors, so that typos are caught instead of silently ignored. It does not
// validate the project; call Validate.
func ParseYAML(data []byte) (*Project, error) {
	p, _, err := parseYAML(data)
	return p, err
}

// MarshalYAML encodes a project as YAML.
func MarshalYAML(p *Project) ([]byte, error) {
	return encodeYAML(yamlSafeProject(p))
}

// MarshalPolicies encodes a policy set as YAML, as ParsePolicies reads it.
func MarshalPolicies(ps *PolicySet) ([]byte, error) {
	return encodeYAML(yamlSafePolicies(ps))
}

func encodeYAML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// yamlValues turns json.Number (what stored definitions hold, to keep large
// numbers exact) into int64 or float64, so that YAML writes a number rather
// than a quoted string. Numbers that fit neither stay as text.
func yamlValues(vals []any) []any {
	if vals == nil {
		return nil
	}
	out := make([]any, len(vals))
	for i, v := range vals {
		out[i] = v
		n, ok := v.(json.Number)
		if !ok {
			continue
		}
		if x, err := n.Int64(); err == nil {
			out[i] = x
		} else if f, err := n.Float64(); err == nil && !math.IsInf(f, 0) {
			out[i] = f
		}
	}
	return out
}

func yamlFilters(in []*Filter) []*Filter {
	if in == nil {
		return nil
	}
	out := make([]*Filter, len(in))
	for i, f := range in {
		c := *f
		c.Values = yamlValues(f.Values)
		out[i] = &c
	}
	return out
}

func yamlSafeProject(p *Project) *Project {
	c := *p
	c.Models = make([]*Model, len(p.Models))
	for i, m := range p.Models {
		mc := *m
		mc.Measures = make([]*Measure, len(m.Measures))
		for j, x := range m.Measures {
			xc := *x
			xc.Filters = yamlFilters(x.Filters)
			mc.Measures[j] = &xc
		}
		if m.Measures == nil {
			mc.Measures = nil
		}
		mc.Segments = make([]*Segment, len(m.Segments))
		for j, x := range m.Segments {
			xc := *x
			xc.Filters = yamlFilters(x.Filters)
			mc.Segments[j] = &xc
		}
		if m.Segments == nil {
			mc.Segments = nil
		}
		c.Models[i] = &mc
	}
	return &c
}

func yamlSafePolicies(ps *PolicySet) *PolicySet {
	c := *ps
	c.Rows = make([]*RowPolicy, len(ps.Rows))
	for i, r := range ps.Rows {
		rc := *r
		rc.Filters = make([]*PolicyFilter, len(r.Filters))
		for j, f := range r.Filters {
			fc := *f
			fc.Values = yamlValues(f.Values)
			rc.Filters[j] = &fc
		}
		if r.Filters == nil {
			rc.Filters = nil
		}
		c.Rows[i] = &rc
	}
	if ps.Rows == nil {
		c.Rows = nil
	}
	return &c
}

// parseYAML decodes data and returns the project plus the line of each field
// path ("models[0].dimensions[1].type").
func parseYAML(data []byte) (*Project, map[string]int, error) {
	if len(data) > MaxFileSize {
		return nil, nil, fmt.Errorf("file is larger than %d bytes", MaxFileSize)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, err
	}
	if root.Kind == 0 {
		return nil, nil, errors.New("file is empty")
	}
	if n := countAliases(&root); n > 0 {
		return nil, nil, errors.New("YAML aliases (*name) are not supported in model files")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var p Project
	if err := dec.Decode(&p); err != nil {
		return nil, nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("a model file must contain exactly one YAML document")
	}
	lines := map[string]int{}
	if len(root.Content) > 0 {
		walk(root.Content[0], "", lines)
	}
	return &p, lines, nil
}

func countAliases(n *yaml.Node) int {
	c := 0
	if n.Kind == yaml.AliasNode {
		c++
	}
	for _, ch := range n.Content {
		c += countAliases(ch)
	}
	return c
}

func walk(n *yaml.Node, path string, lines map[string]int) {
	if path != "" {
		if _, ok := lines[path]; !ok {
			lines[path] = n.Line
		}
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			p := key
			if path != "" {
				p = path + "." + key
			}
			lines[p] = n.Content[i].Line
			walk(n.Content[i+1], p, lines)
		}
	case yaml.SequenceNode:
		for i, ch := range n.Content {
			walk(ch, path+"["+strconv.Itoa(i)+"]", lines)
		}
	}
}

// lineOf returns the line of the longest prefix of path that has one.
func lineOf(lines map[string]int, path string) int {
	for p := path; p != ""; {
		if l, ok := lines[p]; ok {
			return l
		}
		i := strings.LastIndexAny(p, ".[")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return 0
}

// LoadFiles reads model files (*.yaml and *.yml; directories are walked),
// merges their models into one project and validates it. Issues carry the
// file and line they refer to. The project is nil if any file failed to parse.
func LoadFiles(paths []string, opts ValidateOptions) (*Project, Issues) {
	var files []string
	var issues Issues
	for _, p := range paths {
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != p && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if ext := filepath.Ext(path); path == p || ext == ".yaml" || ext == ".yml" {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			issues = append(issues, Issue{Severity: SeverityError, File: p, Message: err.Error()})
		}
	}
	if len(files) == 0 && !issues.HasErrors() {
		issues = append(issues, Issue{Severity: SeverityError, Message: "no model files (*.yaml, *.yml) found"})
	}
	sources := make([]Source, 0, len(files))
	for _, f := range files {
		data, err := readLimited(f)
		if err != nil {
			issues = append(issues, Issue{Severity: SeverityError, File: f, Message: err.Error()})
			continue
		}
		sources = append(sources, Source{File: f, Data: data})
	}
	p, more := Load(sources, opts)
	return p, append(issues, more...)
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The operator chooses which files to validate.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, fmt.Errorf("file is larger than %d bytes", MaxFileSize)
	}
	return data, nil
}

// Source is one model file's contents.
type Source struct {
	File string
	Data []byte
}

var yamlLineRE = regexp.MustCompile(`^yaml: (?:unmarshal errors:\n\s*)?line (\d+): (.*)`)

// Load parses sources, merges their models into one project and validates it.
// See LoadFiles.
func Load(sources []Source, opts ValidateOptions) (*Project, Issues) {
	type origin struct {
		file  string
		index int
		lines map[string]int
	}
	var issues Issues
	merged := &Project{Version: CurrentVersion}
	var origins []origin
	failed := false
	for _, src := range sources {
		p, lines, err := parseYAML(src.Data)
		if err != nil {
			failed = true
			for _, msg := range strings.Split(err.Error(), "\n") {
				msg = strings.TrimSpace(msg)
				if msg == "" || msg == "yaml: unmarshal errors:" {
					continue
				}
				is := Issue{Severity: SeverityError, File: src.File, Message: msg}
				if m := yamlLineRE.FindStringSubmatch(msg); m != nil {
					is.Line, _ = strconv.Atoi(m[1])
					is.Message = m[2]
				} else if strings.HasPrefix(msg, "line ") {
					if n, rest, ok := strings.Cut(strings.TrimPrefix(msg, "line "), ": "); ok {
						is.Line, _ = strconv.Atoi(n)
						is.Message = rest
					}
				}
				issues = append(issues, is)
			}
			continue
		}
		if msg := versionProblem(p.Version); msg != "" {
			issues = append(issues, Issue{Severity: SeverityError, Path: "version", Message: msg, File: src.File, Line: lineOf(lines, "version")})
		}
		for i, m := range p.Models {
			merged.Models = append(merged.Models, m)
			origins = append(origins, origin{file: src.File, index: i, lines: lines})
		}
	}
	if failed {
		return nil, issues
	}
	for _, is := range Validate(merged, opts) {
		if is.Path == "version" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(is.Path, "models[%d]", &n); err == nil && n < len(origins) {
			o := origins[n]
			prefix := fmt.Sprintf("models[%d]", n)
			is.Path = fmt.Sprintf("models[%d]", o.index) + strings.TrimPrefix(is.Path, prefix)
			is.File, is.Line = o.file, lineOf(o.lines, is.Path)
		}
		issues = append(issues, is)
	}
	return merged, issues
}

// ParsePolicies decodes a policy file (row_policies and column_policies).
// Unknown fields, aliases and multiple documents are rejected, as in model
// files. Check the result with ValidatePolicies.
func ParsePolicies(data []byte) (*PolicySet, error) {
	if len(data) > MaxFileSize {
		return nil, fmt.Errorf("file is larger than %d bytes", MaxFileSize)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind == 0 {
		return &PolicySet{}, nil
	}
	if n := countAliases(&root); n > 0 {
		return nil, errors.New("YAML aliases (*name) are not supported in policy files")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var ps PolicySet
	if err := dec.Decode(&ps); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("a policy file must contain exactly one YAML document")
	}
	return &ps, nil
}
