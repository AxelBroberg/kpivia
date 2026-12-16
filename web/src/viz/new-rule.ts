import type { ConditionalRule } from './settings'

/** A fresh rule of a kind for the first column. */
export function newRule(kind: ConditionalRule['kind'], column: string): ConditionalRule {
  if (kind === 'scale') return { kind, column, scale: 'sequential' }
  if (kind === 'bar') return { kind, column }
  return { kind, column, operator: '>', value: 0, status: 'critical' }
}
