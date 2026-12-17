// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

type fakeResolver map[string]string

func (f fakeResolver) Resolve(_ context.Context, ref string) (string, error) {
	if v, ok := f[ref]; ok {
		return v, nil
	}
	return "", errors.New("no such secret")
}

func TestResolveRefs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cfg := datasource.Config{
		Password: "secretref:v:db#pw",
		Options:  map[string]string{"token": "secretref:v:tok", "plain": "x"},
		SSH:      &datasource.SSHConfig{Passphrase: "secretref:v:ph", Password: "literal"},
	}
	s := &Service{deps: Deps{Secrets: fakeResolver{"secretref:v:db#pw": "pw1", "secretref:v:tok": "t1", "secretref:v:ph": "p1"}}}
	if err := s.resolveRefs(ctx, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Password != "pw1" || cfg.Options["token"] != "t1" || cfg.Options["plain"] != "x" || cfg.SSH.Passphrase != "p1" || cfg.SSH.Password != "literal" {
		t.Errorf("resolved config: %+v", cfg)
	}

	// Without a resolver references are refused, and a literal is untouched.
	none := &Service{}
	bad := datasource.Config{Password: "secretref:v:db"}
	if err := none.resolveRefs(ctx, &bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("no resolver: %v", err)
	}
	lit := datasource.Config{Password: "hunter2"}
	if err := none.resolveRefs(ctx, &lit); err != nil || lit.Password != "hunter2" {
		t.Errorf("literal: %v %q", err, lit.Password)
	}
	// A failing store gives an invalid-config error that names no value.
	miss := datasource.Config{Password: "secretref:v:other"}
	if err := s.resolveRefs(ctx, &miss); !errors.Is(err, ErrInvalid) {
		t.Errorf("missing: %v", err)
	}
}
