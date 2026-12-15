# Visualisation library (`@/viz`)

Charts, tables and KPIs for query results, on Apache ECharts 6 (ADR-0005).

```tsx
import { Visualization } from '@/viz'

<Visualization result={queryResult} />                       // picks a chart from the result's shape
<Visualization result={r} type="bar" settings={{ dimension: 'region', measures: ['revenue'] }} />
```

- **Input** is the columnar `QueryResult` from `api/openapi.yaml` (`types.ts`).
- **Contract**: every chart implements `Visualization` (`visualization.ts`): either a pure
  `buildOption(ctx)` returning an ECharts option, or a React component (table, pivot, KPI).
  `registry.ts` lazy-loads one module per type, so ECharts (about 113 KiB gzip) and the map
  geometry only load when a chart is on screen. `echarts.ts` registers only what we use.
- **Smart defaults** (`auto.ts`): picks a chart and its settings from column types, semantic
  roles, cardinality and names. Formatting (`format.ts`) infers currency, percent, duration and
  date granularity; users override per column with `settings.format`.
- **Colour** (`palette.ts`): eight categorical slots, colour-blind safe in their fixed order and
  at least 3:1 against the background in light and dark themes; mirrored in the `--chart-1..8`
  tokens of `index.css`. `palette.test.ts` enforces both. Series past eight fold into "Other";
  `decal` adds patterned fills. Status colours always come with an icon and a label.
- **Conditional formatting** (`conditional.ts`): thresholds with status, colour scales and data
  bars. **Annotations**: reference lines, bands and labelled points on cartesian charts.
- **Accessibility**: every chart has a generated text description (ECharts aria), a
  "show as table" toggle, keyboard-reachable scrolling tables with `aria-sort`, and no
  colour-only meaning.
- **i18n**: messages in `i18n.ts` (English, Swedish); numbers and dates use `Intl` for the locale.

## Testing

- `visual.test.ts` renders every ECharts sample to SVG on the server in both themes and compares
  with `__visual__/*.svg`. Open the SVGs to review; run `pnpm test -u` to accept a change.
- Stories: `pnpm storybook` (samples in `__fixtures__/samples.ts`), and the `/charts` page in the
  app shows them all at once.
