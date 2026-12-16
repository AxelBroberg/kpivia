# Why did this metric move: driver analysis

`POST /api/v1/semantic/drivers` explains the change of a metric between two periods (ADR-0017).

```json
{
  "measure": "orders.return_rate",
  "timeDimension": "orders.created_at",
  "previous": { "from": "2026-11-01T00:00:00Z", "to": "2026-12-01T00:00:00Z" },
  "current": { "from": "2026-12-01T00:00:00Z", "to": "2027-01-01T00:00:00Z" },
  "dimensions": ["orders.region", "orders.channel"]
}
```

- `measure` is a sum or count measure, or a ratio metric whose numerator and denominator are sums or counts. Averages, distinct counts, medians, derived and cumulative metrics are refused with an explanation.
- The periods are half open (`from` inclusive, `to` exclusive) and must not overlap.
- Without `dimensions`, the model's visible string and boolean dimensions are analysed. Personal data dimensions are never analysed.
- Each dimension gets the `topValues` (default 5) largest contributions and an `other` entry for the rest. The contributions, `other` included, add up to the total `change` exactly. For ratios each contribution splits into `rate` (the value's own rate changed) and `mix` (its weight in the total shifted).
- Dimensions are ranked by `concentration`: how much of the absolute movement the listed drivers account for.
- A dimension with more than `maxValues` (default 500) distinct values is listed under `skipped`, because partial data cannot reconcile.
- The queries run as the caller, so row and column policies, masks and data source grants apply. A dimension or measure the caller may not read fails the request with the policy error.

`summary` is a plain-language sentence generated from the numbers, for example "Revenue rose 22.222% from 180 to 220 (+40). The largest driver is Region = north, +60 (150% of the change)."
