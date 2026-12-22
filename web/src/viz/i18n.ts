// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { getFormatRegion } from '@/lib/format-region'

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
  'viz.status.good': 'Good',
  'viz.status.warning': 'Warning',
  'viz.status.serious': 'Serious',
  'viz.status.critical': 'Critical',
  'viz.desc.statuses': 'Status by rule: {list}.',
  'viz.total': 'Total',
  'viz.resizeColumn': 'Width of column {name}',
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
  'viz.status.good': 'Bra',
  'viz.status.warning': 'Varning',
  'viz.status.serious': 'Allvarlig',
  'viz.status.critical': 'Kritisk',
  'viz.desc.statuses': 'Status enligt regel: {list}.',
  'viz.total': 'Totalt',
  'viz.resizeColumn': 'Bredd på kolumnen {name}',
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

const de: VizMessages = {
  'viz.empty': 'Keine Daten zum Anzeigen',
  'viz.loading': 'Diagramm wird geladen…',
  'viz.error': 'Dieses Diagramm konnte nicht gezeichnet werden: {message}',
  'viz.viewTable': 'Als Tabelle anzeigen',
  'viz.viewChart': 'Als Diagramm anzeigen',
  'viz.truncated': 'Die ersten {count} Zeilen werden angezeigt',
  'viz.other': 'Sonstige',
  'viz.status.good': 'Gut',
  'viz.status.warning': 'Warnung',
  'viz.status.serious': 'Ernst',
  'viz.status.critical': 'Kritisch',
  'viz.desc.statuses': 'Status nach Regel: {list}.',
  'viz.total': 'Gesamt',
  'viz.resizeColumn': 'Breite der Spalte {name}',
  'viz.null': '(leer)',
  'viz.rows': '{count} Zeilen',
  'viz.vsPrevious': 'ggü. Vorperiode',
  'viz.vsTarget': 'ggü. Ziel',
  'viz.noChange': 'Keine Veränderung',
  'viz.increase': 'Plus {value}',
  'viz.decrease': 'Minus {value}',
  'viz.desc.chart': '{chart} von {measures} nach {dimension}.',
  'viz.desc.chartNoDim': '{chart} von {measures}.',
  'viz.desc.categories': '{count} Kategorien.',
  'viz.desc.range': 'Höchster Wert {maxLabel} mit {max}; niedrigster Wert {minLabel} mit {min}.',
  'viz.desc.points': '{count} Datenpunkte.',
  'viz.type.table': 'Tabelle',
  'viz.type.pivot': 'Pivot-Tabelle',
  'viz.type.bar': 'Balkendiagramm',
  'viz.type.line': 'Liniendiagramm',
  'viz.type.area': 'Flächendiagramm',
  'viz.type.combo': 'Kombinationsdiagramm',
  'viz.type.pie': 'Kreisdiagramm',
  'viz.type.scatter': 'Streudiagramm',
  'viz.type.kpi': 'Kennzahl',
  'viz.type.gauge': 'Tachometer',
  'viz.type.funnel': 'Trichterdiagramm',
  'viz.type.heatmap': 'Heatmap',
  'viz.type.map': 'Karte',
  'viz.type.sankey': 'Sankey-Diagramm',
  'viz.type.waterfall': 'Wasserfalldiagramm',
  'viz.type.treemap': 'Treemap',
}

const fr: VizMessages = {
  'viz.empty': 'Aucune donnée à afficher',
  'viz.loading': 'Chargement du graphique…',
  'viz.error': 'Ce graphique n’a pas pu être tracé : {message}',
  'viz.viewTable': 'Afficher sous forme de tableau',
  'viz.viewChart': 'Afficher sous forme de graphique',
  'viz.truncated': 'Affichage des {count} premières lignes',
  'viz.other': 'Autres',
  'viz.status.good': 'Bon',
  'viz.status.warning': 'Avertissement',
  'viz.status.serious': 'Grave',
  'viz.status.critical': 'Critique',
  'viz.desc.statuses': 'Statut selon la règle : {list}.',
  'viz.total': 'Total',
  'viz.resizeColumn': 'Largeur de la colonne {name}',
  'viz.null': '(vide)',
  'viz.rows': '{count} lignes',
  'viz.vsPrevious': 'par rapport au précédent',
  'viz.vsTarget': 'par rapport à l’objectif',
  'viz.noChange': 'Aucun changement',
  'viz.increase': 'En hausse de {value}',
  'viz.decrease': 'En baisse de {value}',
  'viz.desc.chart': '{chart} de {measures} par {dimension}.',
  'viz.desc.chartNoDim': '{chart} de {measures}.',
  'viz.desc.categories': '{count} catégories.',
  'viz.desc.range': 'Maximum : {maxLabel} avec {max} ; minimum : {minLabel} avec {min}.',
  'viz.desc.points': '{count} points de données.',
  'viz.type.table': 'Tableau',
  'viz.type.pivot': 'Tableau croisé dynamique',
  'viz.type.bar': 'Diagramme à barres',
  'viz.type.line': 'Graphique linéaire',
  'viz.type.area': 'Graphique en aires',
  'viz.type.combo': 'Graphique combiné',
  'viz.type.pie': 'Graphique circulaire',
  'viz.type.scatter': 'Nuage de points',
  'viz.type.kpi': 'Nombre',
  'viz.type.gauge': 'Jauge',
  'viz.type.funnel': 'Entonnoir',
  'viz.type.heatmap': 'Carte thermique',
  'viz.type.map': 'Carte',
  'viz.type.sankey': 'Diagramme de Sankey',
  'viz.type.waterfall': 'Graphique en cascade',
  'viz.type.treemap': 'Treemap',
}

const nl: VizMessages = {
  'viz.empty': 'Geen gegevens om weer te geven',
  'viz.loading': 'Grafiek wordt geladen…',
  'viz.error': 'Deze grafiek kon niet worden getekend: {message}',
  'viz.viewTable': 'Weergeven als tabel',
  'viz.viewChart': 'Weergeven als grafiek',
  'viz.truncated': 'De eerste {count} rijen worden weergegeven',
  'viz.other': 'Overig',
  'viz.status.good': 'Goed',
  'viz.status.warning': 'Waarschuwing',
  'viz.status.serious': 'Ernstig',
  'viz.status.critical': 'Kritiek',
  'viz.desc.statuses': 'Status volgens regel: {list}.',
  'viz.total': 'Totaal',
  'viz.resizeColumn': 'Breedte van kolom {name}',
  'viz.null': '(leeg)',
  'viz.rows': '{count} rijen',
  'viz.vsPrevious': 'ten opzichte van vorige',
  'viz.vsTarget': 'ten opzichte van doel',
  'viz.noChange': 'Geen wijziging',
  'viz.increase': 'Omhoog {value}',
  'viz.decrease': 'Omlaag {value}',
  'viz.desc.chart': '{chart} van {measures} per {dimension}.',
  'viz.desc.chartNoDim': '{chart} van {measures}.',
  'viz.desc.categories': '{count} categorieën.',
  'viz.desc.range': 'Hoogste {maxLabel} met {max}; laagste {minLabel} met {min}.',
  'viz.desc.points': '{count} datapunten.',
  'viz.type.table': 'Tabel',
  'viz.type.pivot': 'Draaitabel',
  'viz.type.bar': 'Staafdiagram',
  'viz.type.line': 'Lijndiagram',
  'viz.type.area': 'Vlakdiagram',
  'viz.type.combo': 'Combinatiediagram',
  'viz.type.pie': 'Cirkeldiagram',
  'viz.type.scatter': 'Spreidingsdiagram',
  'viz.type.kpi': 'Getal',
  'viz.type.gauge': 'Meter',
  'viz.type.funnel': 'Trechter',
  'viz.type.heatmap': 'Heatmap',
  'viz.type.map': 'Kaart',
  'viz.type.sankey': 'Sankey-diagram',
  'viz.type.waterfall': 'Watervaldiagram',
  'viz.type.treemap': 'Boomkaart',
}

const catalogs: Record<string, VizMessages> = { en, sv, de, fr, nl }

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

/** The interface language: what words (not number formats) are shown in. */
export function interfaceLocale(): string {
  if (typeof document !== 'undefined' && document.documentElement.lang) {
    return document.documentElement.lang
  }
  if (typeof navigator !== 'undefined') return navigator.language
  return 'en'
}

/** The locale for numbers and dates: the chosen region, else the language. */
export function defaultLocale(): string {
  return getFormatRegion() || interfaceLocale()
}
