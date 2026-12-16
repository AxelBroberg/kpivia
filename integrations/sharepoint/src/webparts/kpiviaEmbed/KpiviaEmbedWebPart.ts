// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Version } from '@microsoft/sp-core-library'
import { type IReadonlyTheme, ThemeChangedEventArgs, ThemeProvider } from '@microsoft/sp-component-base'
import {
  type IPropertyPaneConfiguration,
  PropertyPaneDropdown,
  PropertyPaneSlider,
  PropertyPaneTextField,
  PropertyPaneToggle,
} from '@microsoft/sp-property-pane'
import { BaseClientSideWebPart } from '@microsoft/sp-webpart-base'

import * as strings from 'KpiviaEmbedWebPartStrings'

import { buildEmbedUrl, clampHeight, filtersError, isValidResource, parseBaseUrl, parseContentRef } from './embedUrl'
import { type HostTheme, localeMessage, parsePageMessage, themeMessage, tokenMessage } from './hostMessages'

export interface IKpiviaEmbedWebPartProps {
  kpiviaUrl: string
  resource: string
  contentType: 'dashboard' | 'question'
  content: string
  filters: string
  showTitle: boolean
  theme: 'auto' | 'light' | 'dark'
  heightMode: 'auto' | 'fixed'
  height: number
}

/**
 * Shows Kpivia content in an iframe and signs the viewer in: when the page asks,
 * the web part gets an Entra ID token for Kpivia's API with SharePoint's own
 * token provider and passes it to the page over postMessage, to the Kpivia
 * origin only. Nothing is stored; the package holds no tenant data.
 */
export default class KpiviaEmbedWebPart extends BaseClientSideWebPart<IKpiviaEmbedWebPartProps> {
  private frame: HTMLIFrameElement | undefined
  private frameSrc = ''
  private kpiviaOrigin = ''
  private themeProvider: ThemeProvider | undefined
  private siteTheme: IReadonlyTheme | undefined

  protected onInit(): Promise<void> {
    this.themeProvider = this.context.serviceScope.consume(ThemeProvider.serviceKey)
    this.siteTheme = this.themeProvider.tryGetTheme()
    this.themeProvider.themeChangedEvent.add(this, this.onSiteThemeChanged)
    window.addEventListener('message', this.onMessage)
    return Promise.resolve()
  }

  protected onDispose(): void {
    window.removeEventListener('message', this.onMessage)
    this.themeProvider?.themeChangedEvent.remove(this, this.onSiteThemeChanged)
  }

  public render(): void {
    const p = this.properties
    const src = buildEmbedUrl(p, window.location.origin)
    if (!src || !isValidResource(p.resource)) {
      this.frame = undefined
      this.frameSrc = ''
      this.kpiviaOrigin = ''
      const note = document.createElement('p')
      note.textContent = strings.ConfigureMessage
      this.domElement.replaceChildren(note)
      return
    }
    if (!this.frame || this.frameSrc !== src) {
      const frame = document.createElement('iframe')
      frame.title = strings.FrameTitle
      // Scripts and same-origin are what the Kpivia page needs; it gets no
      // top navigation, and the referrer is never sent.
      frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox allow-downloads')
      frame.referrerPolicy = 'no-referrer'
      frame.style.width = '100%'
      frame.style.border = '0'
      frame.src = src
      this.frame = frame
      this.frameSrc = src
      this.kpiviaOrigin = new URL(src).origin
      this.domElement.replaceChildren(frame)
    }
    if (p.heightMode !== 'auto') this.frame.style.height = `${clampHeight(p.height, 600)}px`
    else if (!this.frame.style.height) this.frame.style.height = '400px'
  }

  private readonly onMessage = (event: MessageEvent): void => {
    const frame = this.frame
    // Only the iframe we created, only from the Kpivia origin.
    if (!frame || event.source !== frame.contentWindow || event.origin !== this.kpiviaOrigin) return
    const message = parsePageMessage(event.data)
    if (!message) return
    switch (message.type) {
      case 'ready':
        this.send(themeMessage(this.currentTheme()))
        this.send(localeMessage(this.context.pageContext.cultureInfo.currentUICultureName))
        break
      case 'token-request':
        void this.sendToken(message.nonce)
        break
      case 'resize':
        if (this.properties.heightMode === 'auto') frame.style.height = `${clampHeight(message.height, 400)}px`
        break
      default:
        break
    }
  }

  private async sendToken(nonce: string): Promise<void> {
    if (!isValidResource(this.properties.resource)) return
    try {
      const provider = await this.context.aadTokenProviderFactory.getTokenProvider()
      const token = await provider.getToken(this.properties.resource.trim())
      this.send(tokenMessage(nonce, token))
    } catch {
      // No token: the page reports that sign-in did not arrive in time.
    }
  }

  private send(message: object): void {
    if (this.frame?.contentWindow && this.kpiviaOrigin) {
      this.frame.contentWindow.postMessage(message, this.kpiviaOrigin)
    }
  }

  private currentTheme(): HostTheme {
    if (this.properties.theme === 'light' || this.properties.theme === 'dark') return this.properties.theme
    return this.siteTheme?.isInverted ? 'dark' : 'light'
  }

  private readonly onSiteThemeChanged = (args: ThemeChangedEventArgs): void => {
    this.siteTheme = args.theme
    this.send(themeMessage(this.currentTheme()))
  }

  protected onPropertyPaneFieldChanged(propertyPath: string): void {
    if (propertyPath === 'theme') this.send(themeMessage(this.currentTheme()))
  }

  protected get dataVersion(): Version {
    return Version.parse('1.0')
  }

  protected getPropertyPaneConfiguration(): IPropertyPaneConfiguration {
    return {
      pages: [
        {
          header: { description: strings.PropertyPaneDescription },
          groups: [
            {
              groupName: strings.ConnectionGroupName,
              groupFields: [
                PropertyPaneTextField('kpiviaUrl', {
                  label: strings.KpiviaUrlLabel,
                  description: strings.KpiviaUrlDescription,
                  onGetErrorMessage: (v: string) => (v && !parseBaseUrl(v) ? strings.InvalidUrl : ''),
                }),
                PropertyPaneTextField('resource', {
                  label: strings.ResourceLabel,
                  description: strings.ResourceDescription,
                  onGetErrorMessage: (v: string) => (v && !isValidResource(v) ? strings.InvalidResource : ''),
                }),
              ],
            },
            {
              groupName: strings.ContentGroupName,
              groupFields: [
                PropertyPaneDropdown('contentType', {
                  label: strings.ContentTypeLabel,
                  options: [
                    { key: 'dashboard', text: strings.DashboardOption },
                    { key: 'question', text: strings.QuestionOption },
                  ],
                }),
                PropertyPaneTextField('content', {
                  label: strings.ContentLabel,
                  description: strings.ContentDescription,
                  onGetErrorMessage: (v: string) => (v && !parseContentRef(v) ? strings.InvalidContent : ''),
                }),
                PropertyPaneTextField('filters', {
                  label: strings.FiltersLabel,
                  description: strings.FiltersDescription,
                  multiline: true,
                  rows: 3,
                  onGetErrorMessage: (v: string) => (filtersError(v) ? strings.InvalidFilters : ''),
                }),
              ],
            },
            {
              groupName: strings.AppearanceGroupName,
              groupFields: [
                PropertyPaneDropdown('theme', {
                  label: strings.ThemeLabel,
                  options: [
                    { key: 'auto', text: strings.ThemeAutoOption },
                    { key: 'light', text: strings.ThemeLightOption },
                    { key: 'dark', text: strings.ThemeDarkOption },
                  ],
                }),
                PropertyPaneToggle('showTitle', { label: strings.ShowTitleLabel }),
                PropertyPaneDropdown('heightMode', {
                  label: strings.HeightModeLabel,
                  options: [
                    { key: 'fixed', text: strings.HeightFixedOption },
                    { key: 'auto', text: strings.HeightAutoOption },
                  ],
                }),
                PropertyPaneSlider('height', { label: strings.HeightLabel, min: 200, max: 1600, step: 50, showValue: true }),
              ],
            },
          ],
        },
      ],
    }
  }
}
