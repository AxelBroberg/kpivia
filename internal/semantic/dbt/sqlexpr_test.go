// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt

import (
	"reflect"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestConvertExpr(t *testing.T) {
	tests := []struct{ in, want, err string }{
		{in: "price", want: "${price}"},
		{in: "price * quantity", want: "${price} * ${quantity}"},
		{in: "CASE WHEN is_food THEN price ELSE 0 END", want: "CASE WHEN ${is_food} THEN ${price} ELSE 0 END"},
		{in: "coalesce(amount, 0)", want: "coalesce(${amount}, 0)"},
		{in: "cast(amount as decimal(10, 2))", want: "cast(${amount} as decimal(10, 2))"},
		{in: "amount::numeric", want: "${amount}::numeric"},
		{in: "status = 'it''s done'", want: "${status} = 'it''s done'"},
		{in: `"Order Total" / 100`, want: "${Order Total} / 100"},
		{in: "extract(year from ordered_at)", want: "extract(year from ${ordered_at})"},
		{in: "t.amount", err: "qualified reference"},
		{in: "amount -- comment", err: "comments"},
		{in: "amount /* c */", err: "comments"},
		{in: "{{ var('x') }}", err: "jinja"},
		{in: "{% if x %}1{% endif %}", err: "jinja"},
		{in: "'open", err: "unterminated string"},
	}
	for _, tt := range tests {
		got, err := convertExpr(tt.in)
		if tt.err != "" {
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("convertExpr(%q) error = %v, want %q", tt.in, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("convertExpr(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestParseWhere(t *testing.T) {
	d := func(op semantic.FilterOp, vals ...any) whereCond {
		return whereCond{Entity: "order", Dimension: "status", Op: op, Values: vals}
	}
	ref := "{{ Dimension('order__status') }}"
	tests := []struct {
		in   string
		want []whereCond
		err  string
	}{
		{in: ref + " = 'paid'", want: []whereCond{d(semantic.OpEq, "paid")}},
		{in: ref + " <> 'paid'", want: []whereCond{d(semantic.OpNeq, "paid")}},
		{in: ref + " >= -2.5", want: []whereCond{d(semantic.OpGte, -2.5)}},
		{in: ref + " < 10", want: []whereCond{d(semantic.OpLt, int64(10))}},
		{in: ref + " = TRUE", want: []whereCond{d(semantic.OpEq, true)}},
		{in: ref + " in ('a', 'b')", want: []whereCond{d(semantic.OpIn, "a", "b")}},
		{in: ref + " NOT IN (1)", want: []whereCond{d(semantic.OpNotIn, int64(1))}},
		{in: ref + " is null", want: []whereCond{d(semantic.OpIsNull)}},
		{in: ref + " is not null", want: []whereCond{d(semantic.OpNotNull)}},
		{in: ref + " between 1 and 5", want: []whereCond{d(semantic.OpBetween, int64(1), int64(5))}},
		{in: ref + " like 'ab%'", want: []whereCond{d(semantic.OpStartsWith, "ab")}},
		{in: ref + " like '%ab%'", want: []whereCond{d(semantic.OpContains, "ab")}},
		{in: ref + " = 'a' and " + ref + " != 'b'", want: []whereCond{d(semantic.OpEq, "a"), d(semantic.OpNeq, "b")}},
		{in: "{{ TimeDimension('metric_time') }} >= '2024-01-01'", want: []whereCond{{Dimension: "metric_time", Op: semantic.OpGte, Values: []any{"2024-01-01"}}}},
		{in: ref + " = 'a' or " + ref + " = 'b'", err: "expected AND"},
		{in: ref + " like '%a_b'", err: "LIKE pattern"},
		{in: ref + " = other_column", err: "only literals"},
		{in: "status = 'paid'", err: "expected {{ Dimension"},
		{in: "{{ Dimension('status') }} = 1", err: "entity prefix"},
		{in: "{{ Dimension('a__b__c') }} = 1", err: "multi-hop"},
		{in: "{{ TimeDimension('order__at', 'month') }} = 1", err: "grains"},
		{in: "{{ Entity('order') }} = 1", err: "unsupported filter reference"},
	}
	for _, tt := range tests {
		got, err := parseWhere(tt.in)
		if tt.err != "" {
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("parseWhere(%q) error = %v, want %q", tt.in, err, tt.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseWhere(%q) = %#v, %v; want %#v", tt.in, got, err, tt.want)
		}
	}
}

func TestRefName(t *testing.T) {
	for in, want := range map[string]string{
		"ref('orders')":              "orders",
		`ref("orders")`:              "orders",
		"{{ ref('pkg', 'orders') }}": "orders",
		"ref('orders', v=2)":         "orders",
		"source('raw', 'orders')":    "",
		"orders":                     "",
	} {
		if got := refName(in); got != want {
			t.Errorf("refName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDataType(t *testing.T) {
	for in, want := range map[string]semantic.DataType{
		"bigint": semantic.TypeInteger, "NUMERIC(12,2)": semantic.TypeDecimal, "double precision": semantic.TypeFloat,
		"boolean": semantic.TypeBoolean, "date": semantic.TypeDate, "timestamp": semantic.TypeTimestamp,
		"timestamp with time zone": semantic.TypeTimestampTZ, "timestamptz": semantic.TypeTimestampTZ,
		"varchar(20)": semantic.TypeString, "jsonb": semantic.TypeJSON, "geography": semantic.TypeString,
	} {
		if got := dataType(in); got != want {
			t.Errorf("dataType(%q) = %s, want %s", in, got, want)
		}
	}
}
