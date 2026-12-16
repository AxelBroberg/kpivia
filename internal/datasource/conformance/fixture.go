// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package conformance

import (
	"fmt"
	"strings"
)

// Dialect tells the suite how to write the fixture DDL for an engine.
type Dialect struct {
	// Qualifier prefixes fixture table names, for example "kpivia_test."
	// for a schema; empty for none.
	Qualifier string
	// Type names for each logical type.
	Integer, Float, Decimal, String, Boolean, Date, Timestamp string
	// StringPrefix is prepended to string literals (SQL Server needs N
	// for Unicode literals).
	StringPrefix string
	// DatePrefix and TimestampPrefix are prepended to date and timestamp
	// literals for engines that refuse to coerce strings (Trino needs
	// "DATE " and "TIMESTAMP ").
	DatePrefix, TimestampPrefix string
	// True and False are boolean literals.
	True, False string
	// TableSuffix is appended to CREATE TABLE (ClickHouse needs an engine).
	TableSuffix string
	// NoConstraints omits PRIMARY KEY and FOREIGN KEY clauses for engines
	// that do not support them.
	NoConstraints bool
	// InsertBatch bounds the rows per INSERT; zero means 500.
	InsertBatch int
}

// Fixture table names, unqualified.
const (
	TableCustomers = "kp_customers"
	TableOrders    = "kp_orders"
	TableNumbers   = "kp_numbers"
	TableTypes     = "kp_types"
	// NumberRows is the row count of kp_numbers (values 1..NumberRows).
	NumberRows = 5000
)

// Statements returns the DDL and DML that create and fill the fixture
// tables. Run them in order with a writable connection.
func (d Dialect) Statements() []string {
	q := func(name string) string { return d.Qualifier + name }
	pk, fk := " PRIMARY KEY", fmt.Sprintf(", FOREIGN KEY (customer_id) REFERENCES %s (id)", q(TableCustomers))
	if d.NoConstraints {
		pk, fk = "", ""
	}
	notNull := " NOT NULL"
	stmts := []string{
		fmt.Sprintf("CREATE TABLE %s (id %s%s%s, name %s%s, email %s)%s",
			q(TableCustomers), d.Integer, notNull, pk, d.String, notNull, d.String, d.TableSuffix),
		fmt.Sprintf("CREATE TABLE %s (id %s%s%s, customer_id %s%s, amount %s, ordered_at %s, shipped %s%s)%s",
			q(TableOrders), d.Integer, notNull, pk, d.Integer, notNull, d.Decimal, d.Timestamp, d.Boolean, fk, d.TableSuffix),
		fmt.Sprintf("CREATE TABLE %s (n %s%s)%s", q(TableNumbers), d.Integer, notNull, d.TableSuffix),
		fmt.Sprintf("CREATE TABLE %s (i %s, f %s, d %s, s %s, b %s, dt %s, ts %s, n %s)%s",
			q(TableTypes), d.Integer, d.Float, d.Decimal, d.String, d.Boolean, d.Date, d.Timestamp, d.Integer, d.TableSuffix),
		fmt.Sprintf("INSERT INTO %s (id, name, email) VALUES (1, 'Ada', 'ada@example.com'), (2, 'Linus', NULL), (3, 'Grace', 'grace@example.com')",
			q(TableCustomers)),
		fmt.Sprintf("INSERT INTO %s (id, customer_id, amount, ordered_at, shipped) VALUES "+
			"(1, 1, 12.34, %s'2024-02-29 12:34:56.789', %s), (2, 1, NULL, NULL, NULL), (3, 3, 1000.00, %s'2024-03-01 00:00:00', %s)",
			q(TableOrders), d.TimestampPrefix, d.True, d.TimestampPrefix, d.False),
		fmt.Sprintf("INSERT INTO %s (i, f, d, s, b, dt, ts, n) VALUES "+
			"(42, 1.5, 12.34, %s'héllo, wörld', %s, %s'2024-02-29', %s'2024-02-29 12:34:56.789', NULL)",
			q(TableTypes), d.StringPrefix, d.True, d.DatePrefix, d.TimestampPrefix),
	}
	batch := d.InsertBatch
	if batch <= 0 {
		batch = 500
	}
	for start := 1; start <= NumberRows; start += batch {
		var b strings.Builder
		fmt.Fprintf(&b, "INSERT INTO %s (n) VALUES ", q(TableNumbers))
		for n := start; n < start+batch && n <= NumberRows; n++ {
			if n > start {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "(%d)", n)
		}
		stmts = append(stmts, b.String())
	}
	return stmts
}
