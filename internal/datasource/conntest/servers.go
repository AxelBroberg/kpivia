// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package conntest

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcclickhouse "github.com/testcontainers/testcontainers-go/modules/clickhouse"
	tcmssql "github.com/testcontainers/testcontainers-go/modules/mssql"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// The shared servers below are used by the connector integration tests and
// by other packages that need a live engine (for example the semantic
// layer's dialect tests). Each is started at most once per test binary;
// call Terminate from TestMain.

// Postgres is PostgreSQL 18. Addr returns a URL with sslmode=disable for
// the postgres superuser.
var Postgres = &Server{
	EnvVar: "KPIVIA_TEST_POSTGRES_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcpostgres.Run(ctx, pgtest.MirrorImage("postgres:18"),
			tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword("postgres"),
			tcpostgres.BasicWaitStrategies())
		if err != nil {
			return "", c, err
		}
		u, err := c.ConnectionString(ctx, "sslmode=disable")
		return u, c, err
	},
}

// MySQL is MySQL 8.4 with its time zone tables loaded. Addr returns a
// go-sql-driver DSN (user:pass@tcp(host:port)/) for root.
var MySQL = &Server{
	EnvVar: "KPIVIA_TEST_MYSQL_DSN",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcmysql.Run(ctx, pgtest.MirrorImage("mysql:8.4"), tcmysql.WithUsername("root"), tcmysql.WithPassword(mysqlPassword))
		if err != nil {
			return "", c, err
		}
		// Named time zones (CONVERT_TZ with 'Europe/Stockholm') need the
		// tz tables, which the image leaves empty.
		code, _, err := c.Exec(ctx, []string{"sh", "-c",
			"mysql_tzinfo_to_sql /usr/share/zoneinfo 2>/dev/null | mysql -uroot -p" + mysqlPassword + " mysql"})
		if err != nil {
			return "", c, err
		}
		if code != 0 {
			return "", c, fmt.Errorf("load mysql time zones: exit %d", code)
		}
		addr, err := hostPort(ctx, c, "3306/tcp")
		if err != nil {
			return "", c, err
		}
		return fmt.Sprintf("root:%s@tcp(%s)/", mysqlPassword, addr), c, nil
	},
}

const mysqlPassword = "kpivia"

// MSSQLPassword is the sa password of the MSSQL container.
const MSSQLPassword = "Kpivia-Test-1234"

// MSSQL is SQL Server 2022. Addr returns a sqlserver:// URL for sa without
// a database or query string.
var MSSQL = &Server{
	EnvVar: "KPIVIA_TEST_MSSQL_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcmssql.Run(ctx, "mcr.microsoft.com/mssql/server:2022-latest",
			tcmssql.WithAcceptEULA(), tcmssql.WithPassword(MSSQLPassword))
		if err != nil {
			return "", c, err
		}
		addr, err := hostPort(ctx, c, "1433/tcp")
		if err != nil {
			return "", c, err
		}
		u := url.URL{Scheme: "sqlserver", User: url.UserPassword("sa", MSSQLPassword), Host: addr}
		return u.String(), c, nil
	},
}

// ClickHouse is ClickHouse 25.8 LTS. Addr returns a clickhouse:// URL
// (native protocol, no TLS) for a user with full rights.
var ClickHouse = &Server{
	EnvVar: "KPIVIA_TEST_CLICKHOUSE_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcclickhouse.Run(ctx, pgtest.MirrorImage("clickhouse/clickhouse-server:25.8"),
			tcclickhouse.WithUsername("kpivia"), tcclickhouse.WithPassword("kpivia"))
		if err != nil {
			return "", c, err
		}
		u, err := c.ConnectionString(ctx)
		return u, c, err
	},
}

// Trino is Trino 484 (single node, no authentication) with a writable
// in-memory catalog named "memory". Addr returns an http:// URL.
var Trino = &Server{
	EnvVar: "KPIVIA_TEST_TRINO_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: testcontainers.ContainerRequest{
				Image:        pgtest.MirrorImage("trinodb/trino:484"),
				ExposedPorts: []string{"8080/tcp"},
				Files: []testcontainers.ContainerFile{{
					Reader:            strings.NewReader("connector.name=memory\n"),
					ContainerFilePath: "/etc/trino/catalog/memory.properties",
					FileMode:          0o644,
				}},
				WaitingFor: wait.ForAll(
					wait.ForLog("SERVER STARTED"),
					wait.ForHTTP("/v1/info").WithPort("8080/tcp").
						WithResponseMatcher(func(body io.Reader) bool {
							b, _ := io.ReadAll(body)
							return strings.Contains(string(b), `"starting":false`)
						}),
				).WithDeadline(4 * time.Minute),
			},
			Started: true,
		})
		if err != nil {
			return "", c, err
		}
		addr, err := hostPort(ctx, c, "8080/tcp")
		if err != nil {
			return "", c, err
		}
		return "http://" + addr, c, nil
	},
}

func hostPort(ctx context.Context, c testcontainers.Container, port string) (string, error) {
	host, err := c.Host(ctx)
	if err != nil {
		return "", err
	}
	p, err := c.MappedPort(ctx, port)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, p.Port()), nil
}

// Oracle credentials of the Oracle container: SYSTEM (administrator) and an
// application user that owns the test schema.
const (
	OraclePassword = "Kpivia-Test-1234"
	OracleUser     = "kpivia"
	OracleService  = "FREEPDB1"
)

// Oracle is Oracle Database 23ai Free (the gvenzl slim image). Addr returns
// host:port; connect as SYSTEM or OracleUser with OraclePassword to the
// service OracleService.
var Oracle = &Server{
	EnvVar: "KPIVIA_TEST_ORACLE_ADDR",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: testcontainers.ContainerRequest{
				Image:        pgtest.MirrorImage("gvenzl/oracle-free:23-slim-faststart"),
				ExposedPorts: []string{"1521/tcp"},
				Env: map[string]string{
					"ORACLE_PASSWORD":   OraclePassword,
					"APP_USER":          OracleUser,
					"APP_USER_PASSWORD": OraclePassword,
				},
				WaitingFor: wait.ForAll(wait.ForLog("DATABASE IS READY TO USE!")).WithDeadline(6 * time.Minute),
			},
			Started: true,
		})
		if err != nil {
			return "", c, err
		}
		addr, err := hostPort(ctx, c, "1521/tcp")
		return addr, c, err
	},
}
