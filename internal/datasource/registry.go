// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"fmt"
	"slices"
	"sync"
)

// Registry maps connector kinds to implementations. It is safe for
// concurrent use.
type Registry struct {
	mu         sync.RWMutex
	connectors map[Kind]Connector
}

// NewRegistry returns a registry holding the given connectors.
func NewRegistry(connectors ...Connector) *Registry {
	r := &Registry{connectors: make(map[Kind]Connector)}
	for _, c := range connectors {
		r.Register(c)
	}
	return r
}

// Register adds a connector. It panics if the kind is empty or already
// registered: both are programming errors.
func (r *Registry) Register(c Connector) {
	kind := c.Info().Kind
	if kind == "" {
		panic("datasource: connector with empty kind")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.connectors[kind]; dup {
		panic(fmt.Sprintf("datasource: connector %q registered twice", kind))
	}
	r.connectors[kind] = c
}

// Lookup returns the connector for kind.
func (r *Registry) Lookup(kind Kind) (Connector, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.connectors[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}
	return c, nil
}

// Infos describes every registered connector, sorted by kind.
func (r *Registry) Infos() []Info {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Info, 0, len(r.connectors))
	for _, c := range r.connectors {
		out = append(out, c.Info())
	}
	slices.SortFunc(out, func(a, b Info) int {
		switch {
		case a.Kind < b.Kind:
			return -1
		case a.Kind > b.Kind:
			return 1
		}
		return 0
	})
	return out
}
