// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import 'i18next'

import type { en } from './locales/en'
import type { SectionSources } from './sections'

declare module 'i18next' {
  interface CustomTypeOptions {
    // The document editor strings are a lazily registered bundle (see sections.ts).
    resources: { translation: typeof en & SectionSources }
  }
}
