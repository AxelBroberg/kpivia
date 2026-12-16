// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// Dir is the directory below the repository root that holds content.
const Dir = "content"

const collectionFileName = "collection.yaml"

// Collection is a folder: its path of names from the root, and its text.
type Collection struct {
	Path        []string
	Description string
}

// Item is a content item and the collection (path of names) it is in; an
// empty path is the root.
type Item struct {
	ItemFile
	Path []string
	// Source is the file it was read from, for messages.
	Source string
}

// Tree is the content of a directory, or of an installation.
type Tree struct {
	Collections []Collection
	Items       []Item
}

// Read parses <dir>/content. A missing directory is an error: pushing it
// with -prune would otherwise delete everything.
func Read(dir string) (*Tree, error) {
	root := filepath.Join(dir, Dir)
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	t := &Tree{}
	ids := map[uuid.UUID]string{}
	if err := readDir(root, nil, t, ids); err != nil {
		return nil, err
	}
	return t, nil
}

func readDir(dir string, path []string, t *Tree, ids map[uuid.UUID]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	collections := map[string]string{} // lower-case name -> directory, among siblings
	for _, e := range entries {        // ReadDir sorts by name
		full := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir():
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			c := Collection{Path: append(slices.Clone(path), e.Name())}
			if data, err := readSmall(filepath.Join(full, collectionFileName)); err == nil {
				cf, err := ParseCollection(data)
				if err != nil {
					return fmt.Errorf("%s: %w", filepath.Join(full, collectionFileName), err)
				}
				c.Path[len(c.Path)-1], c.Description = cf.Name, cf.Description
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			key := strings.ToLower(c.Path[len(c.Path)-1])
			if prev, dup := collections[key]; dup {
				return fmt.Errorf("%s: a collection named %q is also in %s", full, c.Path[len(c.Path)-1], prev)
			}
			collections[key] = full
			t.Collections = append(t.Collections, c)
			if err := readDir(full, c.Path, t, ids); err != nil {
				return err
			}
		case e.Type().IsRegular() && isYAML(e.Name()) && e.Name() != collectionFileName:
			data, err := readSmall(full)
			if err != nil {
				return err
			}
			f, err := ParseItem(data)
			if err != nil {
				return fmt.Errorf("%s: %w", full, err)
			}
			if prev, dup := ids[f.ID]; dup {
				return fmt.Errorf("%s: id %s is also used in %s", full, f.ID, prev)
			}
			ids[f.ID] = full
			t.Items = append(t.Items, Item{ItemFile: f, Path: slices.Clone(path), Source: full})
		}
	}
	return nil
}

func isYAML(name string) bool {
	e := filepath.Ext(name)
	return e == ".yaml" || e == ".yml"
}

func readSmall(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The operator names the directory on the command line.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, MaxFileSize)
	}
	return b, nil
}

// Slug turns a name into a file or directory name: letters and digits are
// kept (lower case), anything else becomes a dash.
func Slug(name string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "untitled"
	}
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	return s
}

// Write writes the tree below <dir>/content. Files are named after the slug
// of the name, with the first characters of the id added when a name is
// already taken in that directory. With prune, YAML files and empty
// directories that the tree does not account for are removed; the removed
// paths are returned.
func Write(dir string, t *Tree, prune bool) (removed []string, err error) {
	root := filepath.Join(dir, Dir)
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	dirs := map[string]string{"": root} // collection path key -> directory
	keep := map[string]bool{}
	cols := slices.Clone(t.Collections)
	slices.SortFunc(cols, func(a, b Collection) int { return len(a.Path) - len(b.Path) })
	taken := map[string]bool{}
	for _, c := range cols {
		parent := dirs[pathKey(c.Path[:len(c.Path)-1])]
		name := Slug(c.Path[len(c.Path)-1])
		d := filepath.Join(parent, name)
		for n := 2; taken[d]; n++ {
			d = filepath.Join(parent, fmt.Sprintf("%s-%d", name, n))
		}
		taken[d] = true
		dirs[pathKey(c.Path)] = d
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
		b, err := MarshalCollection(CollectionFile{Name: c.Path[len(c.Path)-1], Description: c.Description})
		if err != nil {
			return nil, err
		}
		f := filepath.Join(d, collectionFileName)
		if err := writeIfChanged(f, b); err != nil {
			return nil, err
		}
		keep[f] = true
	}
	items := slices.Clone(t.Items)
	slices.SortFunc(items, func(a, b Item) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	for _, it := range items {
		d, ok := dirs[pathKey(it.Path)]
		if !ok {
			return nil, fmt.Errorf("item %q is in a collection that does not exist", it.Name)
		}
		base := Slug(it.Name) + "." + it.Kind
		f := filepath.Join(d, base+".yaml")
		if keep[f] {
			f = filepath.Join(d, base+"-"+it.ID.String()[:8]+".yaml")
		}
		b, err := MarshalItem(it.ItemFile)
		if err != nil {
			return nil, err
		}
		if err := writeIfChanged(f, b); err != nil {
			return nil, err
		}
		keep[f] = true
	}
	if !prune {
		return nil, nil
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && isYAML(d.Name()) && !keep[p] {
			if err := os.Remove(p); err != nil { //nolint:gosec // The operator names the directory.
				return err
			}
			rel, _ := filepath.Rel(dir, p)
			removed = append(removed, rel)
		}
		return nil
	})
	if err != nil {
		return removed, err
	}
	// Directories the files were removed from, deepest first.
	var all []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != root {
			all = append(all, p)
		}
		return nil
	})
	slices.Reverse(all)
	for _, p := range all {
		if es, err := os.ReadDir(p); err == nil && len(es) == 0 {
			_ = os.Remove(p)
		}
	}
	return removed, nil
}

func writeIfChanged(path string, b []byte) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == string(b) { //nolint:gosec // The operator names the directory.
		return nil
	}
	return os.WriteFile(path, b, 0o600) //nolint:gosec // The operator names the directory.
}

func pathKey(p []string) string {
	lower := make([]string, len(p))
	for i, s := range p {
		lower[i] = strings.ToLower(s)
	}
	return strings.Join(lower, "\x00")
}
