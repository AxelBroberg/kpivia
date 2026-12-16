// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package telemetry

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

// NewLogExporter creates an OTLP log exporter configured, like the trace
// and metric exporters, by the OTEL_EXPORTER_OTLP_{LOGS_}* variables. Kpivia
// does not ship its application logs over OTLP; the audit log export uses
// this to send audit events to a collector or SIEM.
func NewLogExporter(ctx context.Context) (log.Exporter, error) {
	p, err := protocol(os.LookupEnv, "LOGS")
	if err != nil {
		return nil, err
	}
	var exp log.Exporter
	if p == ProtocolGRPC {
		exp, err = otlploggrpc.New(ctx)
	} else {
		exp, err = otlploghttp.New(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("otlp log exporter (%s): %w", p, err)
	}
	return exp, nil
}

// Resource describes this process (service.name, service.version and
// OTEL_RESOURCE_ATTRIBUTES), as attached to traces and metrics.
func Resource(ctx context.Context) (*resource.Resource, error) { return newResource(ctx) }
