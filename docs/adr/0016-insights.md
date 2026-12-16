# ADR-0016: Insights: driver analysis, anomaly detection and metric digests

- Status: Accepted
- Date: 2026-12-16

## Context

Epic #156 helps people notice and understand change without building dashboards: follow a metric and get a digest (#153), find anomalies (#154) and explain why a metric moved (#155). All three read data about people's business, so the main risk is leaking more than a reader may see, through a digest sent to a team or a background job that runs with too much authority. Statistical features also tend to grow into opaque services, which conflicts with self-hosting (ADR-0002) and with explainable results.

## Decision

**One package, one rule.** `internal/insight` computes insights from an `Executor`: a function that runs a semantic query as one fixed subject. The API builds the executor on the same path as `POST /semantic/query`, so the subject needs a view grant on the data source and every query carries the subject's row and column policies (ADR-0007) and shares the policy-partitioned cache (ADR-0008). The package never talks to a database itself. Background work (digests, detection) builds the executor for the person the result is for, never for the job owner or an administrator. Where a person cannot run the query, they get no number.

**Driver analysis (#155).** Additive measures (sum, count) split into per-value changes. Ratio metrics over additive measures split into a rate effect `w1·(r1−r0)` and a mix effect `(w1−w0)·(r0−R0)` per value, where `w` is the value's share of the denominator and `r` its own rate. Other measures (distinct counts, averages, medians, derived and cumulative metrics) are refused with a reason, because they do not decompose without distortion. Arithmetic is exact (`math/big.Rat` on the values the database returned), so contributions plus `other` equal the total change with no residue. Cost is bounded: two queries per dimension, at most 10 dimensions, a dimension with more than `maxValues` distinct values (default 500, at most 5000) is skipped and reported, because a truncated list could not reconcile. Dimensions flagged as personal data are never analysed, even on request. The summary is generated from the numbers with a fixed template, not by a language model.

**Anomaly detection (#154).** Seasonal robust statistics, no external service: the expected value is the median of the same position in the season over a lookback window (weekday for daily series, hour of day for hourly, none for weekly and monthly), and the scale is the median absolute deviation of past residuals times 1.4826. An observation is anomalous when its robust z-score passes the sensitivity threshold (low 4, medium 3, high 2.5). Every result carries the numbers behind it, so the message can say "2.4 standard deviations above the weekday norm". False-positive controls: a minimum history, a minimum scale, event annotations that suppress known causes, snooze per monitor, and a consecutive-periods option. Monitors run as scheduled River jobs (ADR-0010 shares the registry) as their owner, with a cap on series length, monitors per run and run time.

**Follow a metric and digests (#153).** A follow is (user, metric, optional filters, frequency). A digest is built per recipient with that recipient as subject: value, change against the previous period, sparkline and top drivers all come from queries that person could run. Team digests are a follow owned by a group and delivered per member (each evaluated as that member); a channel without accounts (a Slack or Teams webhook) gets a notice with a link and no numbers unless the owner has the existing send-as-owner right (schedule package). Every message carries an unsubscribe link and a frequency link. The links hold a signed token (HMAC with a key from `internal/crypto`) naming follow and recipient, so they work without a session, only lower or end the follow and cannot read data. Follows are personal data of their owner: deleted with the account, exported with the GDPR toolkit (#57), and audited when created, changed or removed.

## Alternatives considered

- *A language model to explain movements.* Not reproducible, would send business data to a third party, and cannot promise exact reconciliation.
- *Shapley or regression based attribution.* More general, but cost grows quickly with dimensions and the result is harder to reconcile and explain.
- *Run insights as an administrator and filter afterwards.* Filtering after aggregation cannot remove a hidden value's contribution from a total; only compiling with the policies can.
- *External anomaly services (Prophet, cloud APIs).* Violate ADR-0002 and the no-egress default.

## Consequences

Insights are as private as queries. Ratio and sum metrics get exact explanations; other metrics say why they cannot. Detection is simple to explain and tune but misses subtle multi-seasonal patterns; the model can be replaced behind the same interface. Digests cost one query set per recipient, which the cache absorbs when recipients share a policy context.
