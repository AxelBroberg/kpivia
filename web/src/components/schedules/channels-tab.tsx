// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Radio, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { QueryError } from '@/components/admin/common'
import { api, expectOk, unwrap } from '@/api/client'
import {
  channelsQueryOptions,
  type DeliveryChannel,
  type DeliveryChannelInput,
  scheduleKeys,
} from '@/api/schedules'
import { Field } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { SelectField } from '@/components/datasources/source-form'
import { EmptyState } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { ProblemError } from './shared'

const KINDS = ['slack', 'teams', 'webhook'] as const

export function ChannelsTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const list = useQuery(channelsQueryOptions)
  const [editing, setEditing] = useState<DeliveryChannel | 'new' | null>(null)
  const remove = useMutation({
    mutationFn: async (c: DeliveryChannel) => {
      expectOk(
        await api.DELETE('/api/v1/delivery-channels/{channelId}', {
          params: { path: { channelId: c.id } },
        }),
      )
    },
    onSuccess: async (_, c) => {
      toast.success(t('schedules.channels.deleted', { name: c.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.channels() })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const add = (
    <Button
      onClick={() => {
        setEditing('new')
      }}
    >
      <Plus aria-hidden="true" />
      {t('schedules.channels.add')}
    </Button>
  )

  if (list.isPending) return <Skeleton className="h-64 w-full" />
  if (list.isError) {
    return (
      <QueryError
        error={list.error}
        icon={Radio}
        title={t('schedules.tabs.channels')}
        permission="schedules.manage"
      />
    )
  }
  return (
    <section aria-label={t('schedules.tabs.channels')} className="space-y-4">
      <div className="flex justify-end">{list.data.length > 0 && add}</div>
      {list.data.length === 0 ? (
        <EmptyState icon={Radio} title={t('schedules.channels.emptyTitle')} action={add}>
          {t('schedules.channels.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.form.name')}</TableHead>
                <TableHead>{t('schedules.channels.kind')}</TableHead>
                <TableHead className="text-right">{t('schedules.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.data.map((c) => (
                <TableRow key={c.id}>
                  <TableCell className="font-medium">{c.name}</TableCell>
                  <TableCell>
                    <Badge variant="outline">{t(`schedules.channels.kinds.${c.kind}`)}</Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.edit', { name: c.name })}
                        onClick={() => {
                          setEditing(c)
                        }}
                      >
                        <Pencil aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.delete', { name: c.name })}
                        onClick={() => {
                          remove.mutate(c)
                        }}
                      >
                        <Trash2 aria-hidden="true" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      {editing && (
        <ChannelDialog
          channel={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      )}
    </section>
  )
}

function ChannelDialog({
  channel,
  onClose,
}: {
  channel: DeliveryChannel | undefined
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [name, setName] = useState(channel?.name ?? '')
  const [kind, setKind] = useState<DeliveryChannel['kind']>(channel?.kind ?? 'slack')
  // Write-only: never prefilled. Empty keeps the stored value when editing.
  const [url, setUrl] = useState('')
  const [secret, setSecret] = useState('')
  const save = useMutation({
    mutationFn: async (body: DeliveryChannelInput) =>
      channel
        ? unwrap(
            await api.PUT('/api/v1/delivery-channels/{channelId}', {
              params: { path: { channelId: channel.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/delivery-channels', { body })),
    onSuccess: async (c) => {
      toast.success(t('schedules.channels.saved', { name: c.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.channels() })
      onClose()
    },
  })
  const formId = 'channel-form'
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {channel ? t('schedules.channels.editTitle') : t('schedules.channels.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('schedules.channels.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id={formId}
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate({
              name,
              kind,
              ...(url ? { url } : {}),
              ...(kind === 'webhook' && secret ? { secret } : {}),
            })
          }}
        >
          <Field
            label={t('schedules.form.name')}
            value={name}
            maxLength={100}
            required
            onChange={(e) => {
              setName(e.target.value)
            }}
          />
          <SelectField
            label={t('schedules.channels.kind')}
            value={kind}
            onChange={(e) => {
              setKind(e.target.value as DeliveryChannel['kind'])
            }}
          >
            {KINDS.map((k) => (
              <option key={k} value={k}>
                {t(`schedules.channels.kinds.${k}`)}
              </option>
            ))}
          </SelectField>
          <Field
            label={t('schedules.channels.url')}
            hint={t(channel ? 'schedules.channels.urlHintEdit' : 'schedules.channels.urlHint')}
            type="password"
            autoComplete="off"
            spellCheck={false}
            maxLength={2048}
            required={!channel}
            value={url}
            onChange={(e) => {
              setUrl(e.target.value)
            }}
          />
          {kind === 'webhook' && (
            <Field
              label={t('schedules.channels.secret')}
              hint={t(
                channel ? 'schedules.channels.secretHintEdit' : 'schedules.channels.secretHint',
              )}
              type="password"
              autoComplete="off"
              spellCheck={false}
              maxLength={256}
              value={secret}
              onChange={(e) => {
                setSecret(e.target.value)
              }}
            />
          )}
          <ProblemError error={save.error} />
        </form>
        <DialogFooter>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {save.isPending ? t('auth.working') : t('schedules.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
