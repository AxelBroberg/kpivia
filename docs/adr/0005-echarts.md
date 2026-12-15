# ADR-0005: Apache ECharts for visualisations

- Status: Accepted
- Date: 2026-12-15

## Options

ECharts 6, Vega-Lite, Recharts, Observable Plot, D3 directly.

## Decision

Apache ECharts 6: broadest chart catalogue (maps, sankey, funnel, heatmap, gauge), canvas rendering that handles large datasets, theming, accessibility (aria descriptions, decal patterns), Apache-2.0 licence. Charts are wrapped behind our own `Visualization` interface so the library can be swapped per chart type.
