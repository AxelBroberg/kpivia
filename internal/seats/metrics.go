// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package seats

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// The gauges report the usage of the last Refresh. They use the global meter
// provider, so they are no-ops unless telemetry or the Prometheus endpoint is
// configured. Labels are the two seat kinds only.
var (
	mu     sync.Mutex
	latest Usage
	seen   bool
)

func init() {
	meter := otel.Meter("github.com/AxelBroberg/kpivia/internal/seats")
	_, _ = meter.Int64ObservableGauge("kpivia.license.seats.used",
		metric.WithDescription("Active people in the 30-day window, by seat kind (named, viewer)."),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			mu.Lock()
			defer mu.Unlock()
			if seen {
				o.Observe(int64(latest.Named), metric.WithAttributes(attribute.String("kind", "named")))
				o.Observe(int64(latest.Viewers), metric.WithAttributes(attribute.String("kind", "viewer")))
			}
			return nil
		}))
	_, _ = meter.Int64ObservableGauge("kpivia.license.seats.limit",
		metric.WithDescription("Seats the license covers, by seat kind; 0 means no limit."),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			mu.Lock()
			defer mu.Unlock()
			if seen {
				o.Observe(int64(latest.NamedLimit), metric.WithAttributes(attribute.String("kind", "named")))
				o.Observe(int64(latest.ViewerLimit), metric.WithAttributes(attribute.String("kind", "viewer")))
			}
			return nil
		}))
	_, _ = meter.Int64ObservableGauge("kpivia.license.seats.over",
		metric.WithDescription("1 while usage exceeds the licensed seats, else 0."),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			mu.Lock()
			defer mu.Unlock()
			if seen {
				v := int64(0)
				if latest.OverLimit {
					v = 1
				}
				o.Observe(v)
			}
			return nil
		}))
}

func observe(u Usage) {
	mu.Lock()
	defer mu.Unlock()
	latest, seen = u, true
}
