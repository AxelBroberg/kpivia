/**
 * Messages used by the visualisation library. The app adopts i18next later;
 * `VizMessages` keeps the keys in one place so they can move into its
 * resource files unchanged.
 */
const en = {
  'viz.empty': 'No data to display',
  'viz.loading': 'Loading chart…',
  'viz.error': 'This chart could not be drawn: {message}',
  'viz.viewTable': 'Show as table',
  'viz.viewChart': 'Show as chart',
  'viz.truncated': 'Showing the first {count} rows',
  'viz.other': 'Other',
  'viz.total': 'Total',
  'viz.null': '(empty)',
  'viz.rows': '{count} rows',
  'viz.vsPrevious': 'vs previous',
  'viz.vsTarget': 'vs target',
  'viz.noChange': 'No change',
  'viz.increase': 'Up {value}',
  'viz.decrease': 'Down {value}',
  'viz.desc.chart': '{chart} of {measures} by {dimension}.',
  'viz.desc.chartNoDim': '{chart} of {measures}.',
  'viz.desc.categories': '{count} categories.',
  'viz.desc.range': 'Highest {maxLabel} at {max}; lowest {minLabel} at {min}.',
  'viz.desc.points': '{count} data points.',
  'viz.type.table': 'Table',
  'viz.type.pivot': 'Pivot table',
  'viz.type.bar': 'Bar chart',
  'viz.type.line': 'Line chart',
  'viz.type.area': 'Area chart',
  'viz.type.combo': 'Combo chart',
  'viz.type.pie': 'Pie chart',
  'viz.type.scatter': 'Scatter plot',
  'viz.type.kpi': 'Number',
  'viz.type.gauge': 'Gauge',
  'viz.type.funnel': 'Funnel',
  'viz.type.heatmap': 'Heatmap',
  'viz.type.map': 'Map',
  'viz.type.sankey': 'Sankey diagram',
  'viz.type.waterfall': 'Waterfall chart',
  'viz.type.treemap': 'Treemap',
} as const

export type VizMessageKey = keyof typeof en
export type VizMessages = Record<VizMessageKey, string>

const sv: VizMessages = {
  'viz.empty': 'Inga data att visa',
  'viz.loading': 'Laddar diagram…',
  'viz.error': 'Diagrammet kunde inte ritas: {message}',
  'viz.viewTable': 'Visa som tabell',
  'viz.viewChart': 'Visa som diagram',
  'viz.truncated': 'Visar de första {count} raderna',
  'viz.other': 'Övrigt',
  'viz.total': 'Totalt',
  'viz.null': '(tomt)',
  'viz.rows': '{count} rader',
  'viz.vsPrevious': 'mot föregående',
  'viz.vsTarget': 'mot mål',
  'viz.noChange': 'Ingen förändring',
  'viz.increase': 'Upp {value}',
  'viz.decrease': 'Ner {value}',
  'viz.desc.chart': '{chart} av {measures} per {dimension}.',
  'viz.desc.chartNoDim': '{chart} av {measures}.',
  'viz.desc.categories': '{count} kategorier.',
  'viz.desc.range': 'Högst {maxLabel} med {max}; lägst {minLabel} med {min}.',
  'viz.desc.points': '{count} datapunkter.',
  'viz.type.table': 'Tabell',
  'viz.type.pivot': 'Pivottabell',
  'viz.type.bar': 'Stapeldiagram',
  'viz.type.line': 'Linjediagram',
  'viz.type.area': 'Ytdiagram',
  'viz.type.combo': 'Kombinerat diagram',
  'viz.type.pie': 'Cirkeldiagram',
  'viz.type.scatter': 'Punktdiagram',
  'viz.type.kpi': 'Nyckeltal',
  'viz.type.gauge': 'Mätare',
  'viz.type.funnel': 'Tratt',
  'viz.type.heatmap': 'Värmekarta',
  'viz.type.map': 'Karta',
  'viz.type.sankey': 'Sankeydiagram',
  'viz.type.waterfall': 'Vattenfallsdiagram',
  'viz.type.treemap': 'Trädkarta',
}

const catalogs: Record<string, VizMessages> = { en, sv }

export type Translate = (key: VizMessageKey, vars?: Record<string, string | number>) => string

/** Returns a translator for a BCP 47 locale, falling back to English. */
export function createTranslator(locale: string): Translate {
  const lang = locale.toLowerCase().split('-')[0] ?? 'en'
  const messages = catalogs[lang] ?? en
  return (key, vars) =>
    messages[key].replace(/\{(\w+)\}/g, (m, name: string) =>
      vars && name in vars ? String(vars[name]) : m,
    )
}

export function defaultLocale(): string {
  if (typeof document !== 'undefined' && document.documentElement.lang) {
    return document.documentElement.lang
  }
  if (typeof navigator !== 'undefined') return navigator.language
  return 'en'
}
