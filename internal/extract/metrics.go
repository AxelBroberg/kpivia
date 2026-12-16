// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metrics use the global meter provider, so they are no-ops unless telemetry
// or the Prometheus endpoint is configured. Labels are low-cardinality
// (outcome and strategy only): never extract names, ids or data.
var (
	meter = otel.Meter("github.com/AxelBroberg/kpivia/internal/extract")

	refreshes, _ = meter.Int64Counter("kpivia.extract.refresh",
		metric.WithDescription("Extract refreshes finished, by outcome (success, failed, cancelled)."))
	refreshSeconds, _ = meter.Float64Histogram("kpivia.extract.refresh.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of finished extract refreshes."))
	refreshRows, _ = meter.Int64Counter("kpivia.extract.refresh.rows",
		metric.WithDescription("Rows loaded by successful extract refreshes."))
	refreshBytes, _ = meter.Int64Counter("kpivia.extract.refresh.bytes",
		metric.WithUnit("By"), metric.WithDescription("Bytes written by successful extract refreshes."))
)

func recordRefresh(ctx context.Context, outcome string, began, now time.Time, rows, bytes int64) {
	attrs := metric.WithAttributes(attribute.String("outcome", outcome))
	refreshes.Add(ctx, 1, attrs)
	refreshSeconds.Record(ctx, now.Sub(began).Seconds(), attrs)
	if outcome == "success" {
		refreshRows.Add(ctx, rows)
		refreshBytes.Add(ctx, bytes)
	}
}
