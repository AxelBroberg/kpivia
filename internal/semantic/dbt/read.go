// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Limits on what the importer reads, so that a hostile project cannot
// exhaust memory.
const (
	// MaxFileSize is the largest YAML file read from a project.
	MaxFileSize = 4 << 20
	// MaxManifestSize is the largest manifest.json read.
	MaxManifestSize = 256 << 20
	// MaxFiles is the most YAML files read from a project.
	MaxFiles = 10000
)

// readProject reads the semantic models and metrics of a dbt project
// directory: every *.yml and *.yaml under the model paths named in
// dbt_project.yml (default "models").
func readProject(fsys fs.FS) (*project, error) {
	roots := []string{"models"}
	if b, err := readFile(fsys, "dbt_project.yml", MaxFileSize); err == nil {
		var cfg map[string]any
		if err := yaml.Unmarshal(b, &cfg); err != nil {
			return nil, fmt.Errorf("dbt_project.yml: %w", err)
		}
		if paths := lget(cfg, "model-paths"); len(paths) > 0 {
			roots = roots[:0]
			for _, p := range paths {
				if s := str(p); s != "" {
					roots = append(roots, path.Clean(s))
				}
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	} else {
		return nil, errors.New("not a dbt project: dbt_project.yml is missing")
	}

	var files []string
	for _, root := range roots {
		if !fs.ValidPath(root) {
			return nil, fmt.Errorf("dbt_project.yml: model path %q leaves the project", root)
		}
		err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) && p == root {
					return fs.SkipDir
				}
				return err
			}
			if d.IsDir() {
				if p != root && strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil // symlinks and devices are not followed
			}
			if ext := path.Ext(p); ext == ".yml" || ext == ".yaml" {
				files = append(files, p)
				if len(files) > MaxFiles {
					return fmt.Errorf("the project has more than %d YAML files", MaxFiles)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)

	pr := &project{}
	for _, f := range files {
		b, err := readFile(fsys, f, MaxFileSize)
		if err != nil {
			return nil, err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		readYAMLDoc(pr, doc, f)
	}
	return pr, nil
}

// readYAMLDoc adds the semantic content of one dbt properties file.
func readYAMLDoc(pr *project, doc map[string]any, file string) {
	for i, v := range lget(doc, "semantic_models") {
		sm := legacyModel(mapOf(v), fmt.Sprintf("%s: semantic_models[%d]", file, i))
		pr.Models = append(pr.Models, sm)
		for _, name := range sm.CreateMetric {
			pr.Metrics = append(pr.Metrics, &metric{Name: name, Type: "simple", Measure: input{Name: name}, where: sm.where})
		}
	}
	for i, v := range lget(doc, "models") {
		m := mapOf(v)
		if sm := currentModel(pr, m, fmt.Sprintf("%s: models[%d]", file, i)); sm != nil {
			pr.Models = append(pr.Models, sm)
		}
	}
	for i, v := range lget(doc, "metrics") {
		pr.Metrics = append(pr.Metrics, metricOf(mapOf(v), "", fmt.Sprintf("%s: metrics[%d]", file, i)))
	}
}

// currentModel reads a model in the current spec, where a dbt model carries
// semantic_model: {enabled: true} and its columns declare entities and
// dimensions. Its metrics are added to pr. It returns nil for models that
// are not semantic models.
func currentModel(pr *project, m map[string]any, where string) *semModel {
	smv := get(m, "semantic_model")
	sm := mapOf(smv)
	enabled := boolOf(smv) || (sm != nil && (get(sm, "enabled") == nil || boolOf(get(sm, "enabled"))))
	if !enabled {
		return nil
	}
	out := &semModel{
		Name:        sget(m, "name"),
		Label:       sget(m, "label"),
		Description: sget(m, "description"),
		Table:       sget(mget(m, "config"), "alias"),
		Schema:      sget(mget(m, "config"), "schema"),
		Database:    sget(mget(m, "config"), "database"),
		AggTime:     sget(m, "agg_time_dimension"),
		where:       where,
	}
	if out.Table == "" {
		out.Table = out.Name
	}
	if n := sget(sm, "name"); n != "" {
		out.Name = n
	}
	if out.AggTime == "" {
		out.AggTime = sget(sm, "agg_time_dimension")
	}
	for _, c := range lget(m, "columns") {
		cm := mapOf(c)
		col := sget(cm, "name")
		if ev := get(cm, "entity"); present(ev) {
			e := entity{Name: col, Expr: col}
			if s, ok := ev.(string); ok {
				e.Type = strings.ToLower(s)
			} else {
				em := mapOf(ev)
				e.Type = strings.ToLower(sget(em, "type"))
				if n := sget(em, "name"); n != "" {
					e.Name = n
				}
			}
			out.Entities = append(out.Entities, e)
		}
		if dv := get(cm, "dimension"); present(dv) {
			d := dimension{
				Name:        col,
				Description: sget(cm, "description"),
				Expr:        col,
				Granularity: strings.ToLower(sget(cm, "granularity")),
				DataType:    sget(cm, "data_type"),
			}
			if s, ok := dv.(string); ok {
				d.Type = strings.ToLower(s)
			} else {
				dm := mapOf(dv)
				d.Type = strings.ToLower(sget(dm, "type"))
				if n := sget(dm, "name"); n != "" {
					d.Name = n
				}
				d.Label = sget(dm, "label")
				if s := sget(dm, "description"); s != "" {
					d.Description = s
				}
			}
			out.Dimensions = append(out.Dimensions, d)
		}
	}
	ds := mget(m, "derived_semantics")
	for _, v := range lget(ds, "entities") {
		em := mapOf(v)
		out.Entities = append(out.Entities, entity{Name: sget(em, "name"), Type: strings.ToLower(sget(em, "type")), Expr: sget(em, "expr")})
	}
	for _, v := range lget(ds, "dimensions") {
		dm := mapOf(v)
		d := dimension{
			Name:        sget(dm, "name"),
			Label:       sget(dm, "label"),
			Description: sget(dm, "description"),
			Type:        strings.ToLower(sget(dm, "type")),
			Expr:        sget(dm, "expr"),
			Granularity: strings.ToLower(sget(dm, "granularity")),
		}
		if d.Expr == "" {
			d.Expr = d.Name
		}
		out.Dimensions = append(out.Dimensions, d)
	}
	for i, v := range lget(m, "metrics") {
		mm := mapOf(v)
		w := fmt.Sprintf("%s.metrics[%d]", where, i)
		x := metricOf(mm, out.Name, w)
		if x.Type == "simple" || x.Type == "" {
			// A simple metric in the current spec carries its own
			// aggregation: it becomes a measure of this model.
			ms := measure{
				Name:        x.Name,
				Label:       x.Label,
				Description: x.Description,
				Agg:         strings.ToLower(sget(mm, "agg")),
				Expr:        sget(mm, "expr"),
				Percentile:  floatOf(get(mget(mm, "agg_params"), "percentile")),
				Discrete:    boolOf(get(mget(mm, "agg_params"), "use_discrete_percentile")),
				NonAdditive: present(get(mm, "non_additive_dimension")),
			}
			if ms.Expr == "" {
				ms.Expr = ms.Name
			}
			out.Measures = append(out.Measures, ms)
			x.Type = "simple"
			x.Measure = input{Name: x.Name}
		}
		pr.Metrics = append(pr.Metrics, x)
	}
	return out
}

// readManifest reads the semantic models and metrics of a manifest.json
// (or semantic_manifest.json).
func readManifest(r io.Reader) (*project, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxManifestSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxManifestSize {
		return nil, fmt.Errorf("the manifest is larger than %d bytes", MaxManifestSize)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	pr := &project{}
	// manifest.json keys these by unique id; semantic_manifest.json lists them.
	for _, e := range entries(get(doc, "semantic_models")) {
		pr.Models = append(pr.Models, legacyModel(e.v, e.where))
	}
	for _, e := range entries(get(doc, "metrics")) {
		pr.Metrics = append(pr.Metrics, metricOf(e.v, "", e.where))
	}
	if len(pr.Models) == 0 {
		return nil, errors.New("the manifest has no semantic models (is it from dbt 1.6 or later?)")
	}
	return pr, nil
}

type entry struct {
	where string
	v     map[string]any
}

func entries(v any) []entry {
	var out []entry
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, entry{where: k, v: mapOf(x[k])})
		}
	case []any:
		for i, e := range x {
			m := mapOf(e)
			out = append(out, entry{where: fmt.Sprintf("%s[%d]", sget(m, "name"), i), v: m})
		}
	}
	return out
}

func readFile(fsys fs.FS, name string, limit int64) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	return b, nil
}
