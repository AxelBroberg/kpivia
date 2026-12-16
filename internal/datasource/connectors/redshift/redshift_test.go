// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package redshift

import (
	"slices"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestInfo(t *testing.T) {
	info := New().Info()
	if info.Kind != "redshift" || info.Dialect != "redshift" || info.DefaultPort != 5439 {
		t.Fatalf("unexpected info: %+v", info)
	}
	c := info.Capabilities
	if !c.Network || !c.TLS || !c.SSHTunnel || !c.ReadOnly || !c.Cancel || !c.Schemas || !c.ForeignKeys {
		t.Fatalf("unexpected capabilities: %+v", c)
	}
}

func TestRegistry(t *testing.T) {
	r := datasource.NewRegistry(New())
	if _, err := r.Lookup(Kind); err != nil {
		t.Fatal(err)
	}
}

func TestParseConstraint(t *testing.T) {
	cases := []struct {
		def  string
		want constraint
		bad  bool
	}{
		{def: "PRIMARY KEY (id)", want: constraint{columns: []string{"id"}}},
		{def: `PRIMARY KEY ("Order Id", line_no)`, want: constraint{columns: []string{"Order Id", "line_no"}}},
		{def: "FOREIGN KEY (customer_id) REFERENCES customers(id)",
			want: constraint{columns: []string{"customer_id"}, refTable: "customers", refColumns: []string{"id"}}},
		{def: `FOREIGN KEY (a, b) REFERENCES "my schema"."T.x"(c, d)`,
			want: constraint{columns: []string{"a", "b"}, refSchema: "my schema", refTable: "T.x", refColumns: []string{"c", "d"}}},
		{def: `PRIMARY KEY ("a""b")`, want: constraint{columns: []string{`a"b`}}},
		{def: "UNIQUE (a)", bad: true},
		{def: `PRIMARY KEY ("a)`, bad: true},
		{def: "PRIMARY KEY (a,,b)", bad: true},
	}
	for _, c := range cases {
		got, err := parseConstraint(c.def)
		if c.bad {
			if err == nil {
				t.Errorf("%q: expected error, got %+v", c.def, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.def, err)
			continue
		}
		if !slices.Equal(got.columns, c.want.columns) || got.refSchema != c.want.refSchema ||
			got.refTable != c.want.refTable || !slices.Equal(got.refColumns, c.want.refColumns) {
			t.Errorf("%q: got %+v, want %+v", c.def, got, c.want)
		}
	}
}

func TestColumnType(t *testing.T) {
	cases := map[string]datasource.Type{
		"integer":                     datasource.TypeInteger,
		"bigint":                      datasource.TypeInteger,
		"smallint":                    datasource.TypeInteger,
		"double precision":            datasource.TypeFloat,
		"real":                        datasource.TypeFloat,
		"numeric":                     datasource.TypeDecimal,
		"boolean":                     datasource.TypeBoolean,
		"character varying":           datasource.TypeString,
		"character":                   datasource.TypeString,
		"date":                        datasource.TypeDate,
		"timestamp without time zone": datasource.TypeTimestamp,
		"timestamp with time zone":    datasource.TypeTimestamp,
		"time without time zone":      datasource.TypeTime,
		"interval year to month":      datasource.TypeString,
		"super":                       datasource.TypeJSON,
		"geometry":                    datasource.TypeUnknown,
	}
	for in, want := range cases {
		if got := columnType(in); got != want {
			t.Errorf("columnType(%q) = %q, want %q", in, got, want)
		}
	}
}
