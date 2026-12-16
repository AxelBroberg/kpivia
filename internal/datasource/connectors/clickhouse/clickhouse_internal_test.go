// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package clickhouse

import (
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestColumnType(t *testing.T) {
	for _, tc := range []struct {
		name       string
		typ        datasource.Type
		prec, scal int32
	}{
		{"Int64", datasource.TypeInteger, 0, 0},
		{"Nullable(UInt32)", datasource.TypeInteger, 0, 0},
		{"UInt64", datasource.TypeDecimal, 20, 0},
		{"Int256", datasource.TypeDecimal, 77, 0},
		{"Decimal(10, 2)", datasource.TypeDecimal, 10, 2},
		{"Nullable(Decimal64(4))", datasource.TypeDecimal, 18, 4},
		{"Float32", datasource.TypeFloat, 0, 0},
		{"Bool", datasource.TypeBoolean, 0, 0},
		{"Date32", datasource.TypeDate, 0, 0},
		{"DateTime64(3, 'Europe/Stockholm')", datasource.TypeTimestamp, 0, 0},
		{"LowCardinality(Nullable(String))", datasource.TypeString, 0, 0},
		{"FixedString(16)", datasource.TypeString, 0, 0},
		{"Enum8('a' = 1, 'b' = 2)", datasource.TypeString, 0, 0},
		{"UUID", datasource.TypeString, 0, 0},
		{"Array(Nullable(Int32))", datasource.TypeJSON, 0, 0},
		{"Map(String, UInt64)", datasource.TypeJSON, 0, 0},
		{"Nullable(Nothing)", datasource.TypeUnknown, 0, 0},
		{"AggregateFunction(uniq, UInt64)", datasource.TypeUnknown, 0, 0},
	} {
		typ, p, s := columnType(tc.name)
		if typ != tc.typ || p != tc.prec || s != tc.scal {
			t.Errorf("%s: got %s(%d,%d), want %s(%d,%d)", tc.name, typ, p, s, tc.typ, tc.prec, tc.scal)
		}
	}
}

func TestUnwrapNullable(t *testing.T) {
	for in, want := range map[string]bool{
		"String": false, "Nullable(String)": true, "LowCardinality(Nullable(String))": true,
		"Array(Nullable(Int8))": false,
	} {
		if _, got := unwrap(in); got != want {
			t.Errorf("%s: nullable %v, want %v", in, got, want)
		}
	}
}

func TestNormalise(t *testing.T) {
	ts := time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
	id := uuid.MustParse("01940000-0000-7000-8000-000000000001")
	for _, tc := range []struct{ in, want any }{
		{ts, ts},
		{net.ParseIP("10.0.0.1"), "10.0.0.1"},
		{id, id.String()},
		{float32(1.5), 1.5},
		{int32(-7), int64(-7)},
		{uint32(7), int64(7)},
		{uint64(1 << 63), uint64(1 << 63)},
		{*big.NewInt(-5), "-5"},
		{big.NewInt(5), "5"},
	} {
		if got := normalise(nil, tc.in); got != tc.want {
			t.Errorf("normalise(%#v) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

func TestOptions(t *testing.T) {
	cfg := datasource.Config{Host: "ch.example.com", Username: "bi", Password: "pw"}
	o, err := options(cfg, datasource.Env{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Addr[0] != "ch.example.com:9440" {
		t.Errorf("TLS by default should use 9440, got %s", o.Addr[0])
	}
	if o.Auth.Database != "default" || o.Settings["readonly"] != 2 || o.Settings["join_use_nulls"] != 1 {
		t.Errorf("options: %+v", o)
	}
	cfg.TLS.Mode = datasource.TLSDisable
	if o, _ = options(cfg, datasource.Env{}); o.Addr[0] != "ch.example.com:9000" {
		t.Errorf("plain default port: %s", o.Addr[0])
	}
	cfg.Port = 70000
	if _, err := options(cfg, datasource.Env{}); err == nil {
		t.Error("port out of range accepted")
	}
}
