// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Component, type ReactNode } from 'react'

interface Props {
  fallback: (message: string) => ReactNode
  /** Changing the key of the content resets the boundary. */
  resetKey: unknown
  children: ReactNode
}

interface State {
  error: string | null
  resetKey: unknown
}

/** Keeps one broken chart from taking down the page around it. */
export class ChartErrorBoundary extends Component<Props, State> {
  override state: State = { error: null, resetKey: this.props.resetKey }

  static getDerivedStateFromError(error: unknown): Partial<State> {
    return { error: error instanceof Error ? error.message : String(error) }
  }

  static getDerivedStateFromProps(props: Props, state: State): Partial<State> | null {
    return props.resetKey === state.resetKey ? null : { error: null, resetKey: props.resetKey }
  }

  override render() {
    return this.state.error === null ? this.props.children : this.props.fallback(this.state.error)
  }
}
