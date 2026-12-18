// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package licenseadmin

import (
	"context"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// The gauges read the license at scrape time. They use the global meter
// provider, so they are no-ops unless telemetry or the Prometheus endpoint is
// configured. Labels are the status and plan only: never the license id or
// the company.
var current atomic.Pointer[Service]

func observeFrom(s *Service) { current.Store(s) }

func init() {
	meter := otel.Meter("github.com/AxelBroberg/kpivia/internal/licenseadmin")
	_, _ = meter.Int64ObservableGauge("kpivia.license.info",
		metric.WithDescription("1 for the current license status and edition (labels status, plan)."),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			if s := current.Load(); s != nil {
				snap := s.License.Snapshot()
				o.Observe(1, metric.WithAttributes(
					attribute.String("status", string(snap.Status)), attribute.String("plan", string(snap.Plan))))
			}
			return nil
		}))
	_, _ = meter.Float64ObservableGauge("kpivia.license.expiry.seconds",
		metric.WithUnit("s"),
		metric.WithDescription("Seconds until the license expires; negative once expired. Absent without a license."),
		metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
			if s := current.Load(); s != nil {
				if snap := s.License.Snapshot(); !snap.Expires.IsZero() {
					o.Observe(snap.Expires.Sub(s.Now()).Seconds())
				}
			}
			return nil
		}))
	_, _ = meter.Float64ObservableGauge("kpivia.license.grace.seconds",
		metric.WithUnit("s"),
		metric.WithDescription("Seconds until paid features switch off after expiry; negative once they have. Absent without a license."),
		metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
			if s := current.Load(); s != nil {
				if snap := s.License.Snapshot(); !snap.GraceEnds.IsZero() {
					o.Observe(snap.GraceEnds.Sub(s.Now()).Seconds())
				}
			}
			return nil
		}))
}
