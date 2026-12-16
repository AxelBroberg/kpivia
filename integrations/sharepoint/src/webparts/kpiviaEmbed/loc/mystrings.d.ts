// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

declare interface IKpiviaEmbedWebPartStrings {
  PropertyPaneDescription: string
  ConnectionGroupName: string
  ContentGroupName: string
  AppearanceGroupName: string
  KpiviaUrlLabel: string
  KpiviaUrlDescription: string
  ResourceLabel: string
  ResourceDescription: string
  ContentTypeLabel: string
  DashboardOption: string
  QuestionOption: string
  ContentLabel: string
  ContentDescription: string
  FiltersLabel: string
  FiltersDescription: string
  ThemeLabel: string
  ThemeAutoOption: string
  ThemeLightOption: string
  ThemeDarkOption: string
  ShowTitleLabel: string
  HeightModeLabel: string
  HeightFixedOption: string
  HeightAutoOption: string
  HeightLabel: string
  InvalidUrl: string
  InvalidResource: string
  InvalidContent: string
  InvalidFilters: string
  ConfigureMessage: string
  FrameTitle: string
}

declare module 'KpiviaEmbedWebPartStrings' {
  const strings: IKpiviaEmbedWebPartStrings
  export = strings
}
