// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  EXTRACT_MODES,
  type ExtractMode,
  extractKeys,
  extractModeQueryOptions,
  setExtractMode,
} from '@/api/extracts'
import { SelectField } from '@/components/datasources/source-form'

/**
 * How queries on a data source use extracts. Renders nothing when the caller
 * may not read extracts (the API answers 403) or the request fails.
 */
export function ExtractModeSelect({ dataSourceId }: { dataSourceId: string }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const mode = useQuery(extractModeQueryOptions(dataSourceId))
  const save = useMutation({
    mutationFn: async (next: ExtractMode) => setExtractMode(dataSourceId, next),
    onSuccess: (saved) => {
      queryClient.setQueryData(extractKeys.mode(dataSourceId), saved)
      toast.success(t('extracts.mode.saved'))
    },
    onError: () => {
      toast.error(t('extracts.mode.failed'))
    },
  })
  if (!mode.data) return null
  const current = save.isPending ? save.variables : mode.data.mode
  return (
    <section aria-labelledby="extract-mode-title" className="mt-6 max-w-2xl">
      <div className="rounded-xl border bg-card p-6">
        <h2 id="extract-mode-title" className="mb-4 text-base font-semibold">
          {t('extracts.mode.title')}
        </h2>
        <SelectField
          label={t('extracts.mode.label')}
          hint={t(`extracts.mode.${current}Hint`)}
          value={current}
          disabled={save.isPending}
          onChange={(e) => {
            const v = EXTRACT_MODES.find((m) => m === e.target.value)
            if (v) save.mutate(v)
          }}
        >
          {EXTRACT_MODES.map((m) => (
            <option key={m} value={m}>
              {t(`extracts.mode.${m}`)}
            </option>
          ))}
        </SelectField>
      </div>
    </section>
  )
}
