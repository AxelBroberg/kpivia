// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package oracle

import (
	"database/sql"
	"errors"
	"net"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestCheckReadOnly(t *testing.T) {
	for _, q := range []string{
		"SELECT 1 FROM dual", "select 1 from dual", "  (SELECT 1 FROM dual)", "/* c */ WITH a AS (SELECT 1 x FROM dual) SELECT * FROM a",
		"-- note\nSELECT 1 FROM dual", "WITH FUNCTION f RETURN NUMBER IS BEGIN RETURN 1; END; SELECT f FROM dual",
	} {
		if err := checkReadOnly(q); err != nil {
			t.Errorf("%q: %v", q, err)
		}
	}
	for _, q := range []string{
		"INSERT INTO t VALUES (1)", "DELETE FROM t", "DROP TABLE t", "CREATE TABLE t (x NUMBER)", "BEGIN NULL; END;",
		"ALTER SESSION SET TIME_ZONE = 'UTC'", "SELECTX 1", "-- only a comment", "SET TRANSACTION READ WRITE", "COMMIT", "",
		"CALL p()", "MERGE INTO t USING dual ON (1=1) WHEN MATCHED THEN UPDATE SET x = 1",
	} {
		if err := checkReadOnly(q); !errors.Is(err, ErrNotReadOnly) {
			t.Errorf("%q: err = %v", q, err)
		}
	}
}

func TestColumnType(t *testing.T) {
	n := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }
	none := sql.NullInt64{}
	for _, c := range []struct {
		typ       string
		precision sql.NullInt64
		scale     sql.NullInt64
		want      datasource.Type
	}{
		{"NUMBER", n(18), n(0), datasource.TypeInteger},
		{"NUMBER", n(10), n(2), datasource.TypeDecimal},
		{"NUMBER", n(38), n(0), datasource.TypeDecimal},
		{"NUMBER", none, none, datasource.TypeDecimal},
		{"BINARY_DOUBLE", none, none, datasource.TypeFloat},
		{"VARCHAR2", none, none, datasource.TypeString},
		{"DATE", none, none, datasource.TypeTimestamp},
		{"TIMESTAMP(6)", none, none, datasource.TypeTimestamp},
		{"TIMESTAMP(6) WITH TIME ZONE", none, none, datasource.TypeTimestamp},
		{"BLOB", none, none, datasource.TypeBinary},
		{"SDO_GEOMETRY", none, none, datasource.TypeUnknown},
	} {
		if got := columnType(c.typ, c.precision, c.scale); got != c.want {
			t.Errorf("%s: %s, want %s", c.typ, got, c.want)
		}
	}
	if got := databaseType("NUMBER", n(10), n(2)); got != "NUMBER(10,2)" {
		t.Errorf("databaseType = %q", got)
	}
}

func TestOpenValidation(t *testing.T) {
	good := datasource.Config{Host: "db.example.com", Database: "FREEPDB1", Username: "u", Password: "p"}
	for name, mut := range map[string]func(*datasource.Config){
		"no host":     func(c *datasource.Config) { c.Host = "" },
		"no service":  func(c *datasource.Config) { c.Database = "" },
		"no username": func(c *datasource.Config) { c.Username = "" },
	} {
		cfg := good
		mut(&cfg)
		_, err := datasource.Open(t.Context(), New(), cfg, datasource.OpenOptions{Dialer: &net.Dialer{}})
		if !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestInfo(t *testing.T) {
	info := New().Info()
	if info.Kind != Kind || info.Dialect != "oracle" || info.DefaultPort != 1521 || !info.Capabilities.ReadOnly {
		t.Errorf("info = %+v", info)
	}
}
