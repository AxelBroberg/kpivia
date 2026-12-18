// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import i18n from 'i18next'

import type { brandingEn } from './locales/branding.en'
import type { documentsEn } from './locales/documents.en'
import type { DeepPartial, Translations } from './locales/en'
import type { formatEn } from './locales/format.en'
import type { governanceEn } from './locales/governance.en'
import type { gridEn } from './locales/grid.en'
import type { licenseAdminEn } from './locales/licenseAdmin.en'
import type { privacyEn } from './locales/privacy.en'
import type { reportsEn } from './locales/reports.en'
import type { samlEn } from './locales/saml.en'
import type { workspacesEn } from './locales/workspaces.en'
import type { schedulesEn } from './locales/schedules.en'
import type { scimEn } from './locales/scim.en'
import { type CatalogueLanguage, catalogueOf, LANGUAGES, type Language } from './locales/registry'

/**
 * Lazy catalogue sections. Strings that only one feature's routes need live in
 * their own modules (`locales/<section>.<lang>.ts`) instead of the English
 * catalogue, which is bundled into the entry chunk. A route awaits
 * `ensureSections('<name>')` in its loader; the keys keep their usual
 * `<section>.*` paths in the default namespace. Languages without a module for
 * a section fall back to English. The catalogue test checks every section
 * against English like the main catalogue.
 */
export interface SectionSources {
  branding: typeof brandingEn
  documents: typeof documentsEn
  governance: typeof governanceEn
  grid: typeof gridEn
  licenseAdmin: typeof licenseAdminEn
  saml: typeof samlEn
  scim: typeof scimEn
  schedules: typeof schedulesEn
  privacy: typeof privacyEn
  reports: typeof reportsEn
  format: typeof formatEn
  workspaces: typeof workspacesEn
}
export type SectionName = keyof SectionSources
/** A complete translation of a section (English-complete locales). */
export type SectionResources<K extends SectionName> = Translations<SectionSources[K]>
/** A translation that may lag behind English (machine-translated locales). */
export type PartialSectionResources<K extends SectionName> = DeepPartial<SectionResources<K>>

type Loader = () => Promise<object>

const loaders: Record<SectionName, Partial<Record<CatalogueLanguage, Loader>>> = {
  branding: {
    en: async () => (await import('./locales/branding.en')).brandingEn,
    sv: async () => (await import('./locales/branding.sv')).brandingSv,
    de: async () => (await import('./locales/branding.de')).brandingDe,
    fr: async () => (await import('./locales/branding.fr')).brandingFr,
    nl: async () => (await import('./locales/branding.nl')).brandingNl,
  },
  documents: {
    en: async () => (await import('./locales/documents.en')).documentsEn,
    sv: async () => (await import('./locales/documents.sv')).documentsSv,
    de: async () => (await import('./locales/documents.de')).documentsDe,
    fr: async () => (await import('./locales/documents.fr')).documentsFr,
    nl: async () => (await import('./locales/documents.nl')).documentsNl,
  },
  governance: {
    en: async () => (await import('./locales/governance.en')).governanceEn,
    sv: async () => (await import('./locales/governance.sv')).governanceSv,
    de: async () => (await import('./locales/governance.de')).governanceDe,
    fr: async () => (await import('./locales/governance.fr')).governanceFr,
    nl: async () => (await import('./locales/governance.nl')).governanceNl,
  },
  grid: {
    en: async () => (await import('./locales/grid.en')).gridEn,
    sv: async () => (await import('./locales/grid.sv')).gridSv,
    de: async () => (await import('./locales/grid.de')).gridDe,
    fr: async () => (await import('./locales/grid.fr')).gridFr,
    nl: async () => (await import('./locales/grid.nl')).gridNl,
  },
  licenseAdmin: {
    en: async () => (await import('./locales/licenseAdmin.en')).licenseAdminEn,
    sv: async () => (await import('./locales/licenseAdmin.sv')).licenseAdminSv,
    de: async () => (await import('./locales/licenseAdmin.de')).licenseAdminDe,
    fr: async () => (await import('./locales/licenseAdmin.fr')).licenseAdminFr,
    nl: async () => (await import('./locales/licenseAdmin.nl')).licenseAdminNl,
  },
  saml: {
    en: async () => (await import('./locales/saml.en')).samlEn,
    sv: async () => (await import('./locales/saml.sv')).samlSv,
    de: async () => (await import('./locales/saml.de')).samlDe,
    fr: async () => (await import('./locales/saml.fr')).samlFr,
    nl: async () => (await import('./locales/saml.nl')).samlNl,
  },
  scim: {
    en: async () => (await import('./locales/scim.en')).scimEn,
    sv: async () => (await import('./locales/scim.sv')).scimSv,
    de: async () => (await import('./locales/scim.de')).scimDe,
    fr: async () => (await import('./locales/scim.fr')).scimFr,
    nl: async () => (await import('./locales/scim.nl')).scimNl,
  },
  schedules: {
    en: async () => (await import('./locales/schedules.en')).schedulesEn,
    sv: async () => (await import('./locales/schedules.sv')).schedulesSv,
    de: async () => (await import('./locales/schedules.de')).schedulesDe,
    fr: async () => (await import('./locales/schedules.fr')).schedulesFr,
    nl: async () => (await import('./locales/schedules.nl')).schedulesNl,
  },
  privacy: {
    en: async () => (await import('./locales/privacy.en')).privacyEn,
    sv: async () => (await import('./locales/privacy.sv')).privacySv,
    de: async () => (await import('./locales/privacy.de')).privacyDe,
    fr: async () => (await import('./locales/privacy.fr')).privacyFr,
    nl: async () => (await import('./locales/privacy.nl')).privacyNl,
  },
  reports: {
    en: async () => (await import('./locales/reports.en')).reportsEn,
    sv: async () => (await import('./locales/reports.sv')).reportsSv,
    de: async () => (await import('./locales/reports.de')).reportsDe,
    fr: async () => (await import('./locales/reports.fr')).reportsFr,
    nl: async () => (await import('./locales/reports.nl')).reportsNl,
  },
  workspaces: {
    en: async () => (await import('./locales/workspaces.en')).workspacesEn,
    sv: async () => (await import('./locales/workspaces.sv')).workspacesSv,
    de: async () => (await import('./locales/workspaces.de')).workspacesDe,
    fr: async () => (await import('./locales/workspaces.fr')).workspacesFr,
    nl: async () => (await import('./locales/workspaces.nl')).workspacesNl,
  },
  format: {
    en: async () => (await import('./locales/format.en')).formatEn,
    sv: async () => (await import('./locales/format.sv')).formatSv,
    de: async () => (await import('./locales/format.de')).formatDe,
    fr: async () => (await import('./locales/format.fr')).formatFr,
    nl: async () => (await import('./locales/format.nl')).formatNl,
  },
}

export const SECTION_NAMES = Object.keys(loaders) as SectionName[]

/** The section's translation for a catalogue language, if it has one. */
export async function loadSection(
  name: SectionName,
  language: Language,
): Promise<object | undefined> {
  return loaders[name][catalogueOf(language)]?.()
}

const required = new Set<SectionName>()

async function register(name: SectionName, catalogue: CatalogueLanguage) {
  const strings = await loaders[name][catalogue]?.()
  if (strings) i18n.addResourceBundle(catalogue, 'translation', { [name]: strings }, true, true)
}

/** Registers the sections already required for a language (used when it is loaded). */
export async function registerRequiredSections(catalogue: CatalogueLanguage) {
  await Promise.all([...required].map((name) => register(name, catalogue)))
}

/** Loads sections for English and the active language; await it in route loaders. */
export async function ensureSections(...names: SectionName[]): Promise<void> {
  for (const name of names) required.add(name)
  const active = (LANGUAGES as readonly string[]).includes(i18n.language)
    ? catalogueOf(i18n.language as Language)
    : 'en'
  const targets = new Set<CatalogueLanguage>(['en', active])
  await Promise.all(names.flatMap((name) => [...targets].map((c) => register(name, c))))
}
