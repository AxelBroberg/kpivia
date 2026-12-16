// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FolderOpen, Save } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { analysesQueryOptions, getAnalysis, saveAnalysis, type Analysis } from '@/api/analyses'
import { QueryError } from '@/components/admin/common'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { GridQuery } from '@/grid/contract'

interface Props {
  /** The analysis being edited, if it was opened or saved before. */
  current?: { id: string; name: string; version: number }
  /** Latest query of the grid; absent until it has rendered. */
  query?: GridQuery
  onSaved: (a: Analysis) => void
  onOpen: (a: Analysis) => void
}

/** Save the steps of the grid as a versioned, permissioned content item, or open one. */
export function AnalysisMenu({ current, query, onSaved, onOpen }: Props) {
  const { t } = useTranslation()
  const [dialog, setDialog] = useState<'save' | 'open' | null>(null)
  return (
    <>
      <Button
        variant="outline"
        disabled={!query}
        onClick={() => {
          setDialog('save')
        }}
      >
        <Save aria-hidden="true" />
        {t('grid.save.save')}
      </Button>
      <Button
        variant="outline"
        onClick={() => {
          setDialog('open')
        }}
      >
        <FolderOpen aria-hidden="true" />
        {t('grid.save.open')}
      </Button>
      {dialog === 'save' && query && (
        <SaveDialog
          current={current}
          query={query}
          onClose={() => {
            setDialog(null)
          }}
          onSaved={onSaved}
        />
      )}
      {dialog === 'open' && (
        <OpenDialog
          onClose={() => {
            setDialog(null)
          }}
          onOpen={onOpen}
        />
      )}
    </>
  )
}

function SaveDialog({
  current,
  query,
  onClose,
  onSaved,
}: {
  current: Props['current']
  query: GridQuery
  onClose: () => void
  onSaved: (a: Analysis) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const [name, setName] = useState(current?.name ?? '')
  const [asNew, setAsNew] = useState(false)
  const save = useMutation({
    mutationFn: () =>
      saveAnalysis({
        id: asNew ? undefined : current?.id,
        version: asNew ? undefined : current?.version,
        name: name.trim(),
        query,
      }),
    onSuccess: (a) => {
      void queryClient.invalidateQueries({ queryKey: ['content'] })
      toast.success(t('grid.save.saved'))
      onSaved(a)
      onClose()
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('grid.save.title')}</DialogTitle>
          <DialogDescription>{t('grid.save.body')}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) save.mutate()
          }}
        >
          <div className="space-y-1">
            <Label htmlFor={`${id}-n`}>{t('grid.save.name')}</Label>
            <Input
              id={`${id}-n`}
              value={name}
              maxLength={200}
              onChange={(e) => {
                setName(e.target.value)
              }}
            />
          </div>
          {current && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={asNew}
                onChange={(e) => {
                  setAsNew(e.target.checked)
                }}
              />
              {t('grid.save.asNew')}
            </label>
          )}
          {save.isError && (
            <p role="alert" className="text-sm text-destructive">
              {save.error.message}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('grid.dialog.cancel')}
            </Button>
            <Button type="submit" disabled={!name.trim() || save.isPending}>
              {t('grid.save.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function OpenDialog({ onClose, onOpen }: { onClose: () => void; onOpen: (a: Analysis) => void }) {
  const { t } = useTranslation()
  const list = useQuery(analysesQueryOptions)
  const open = useMutation({
    mutationFn: (id: string) => getAnalysis(id),
    onSuccess: (a) => {
      onOpen(a)
      onClose()
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('grid.save.openTitle')}</DialogTitle>
          <DialogDescription>{t('grid.save.openBody')}</DialogDescription>
        </DialogHeader>
        {list.isError && (
          <QueryError
            error={list.error}
            icon={FolderOpen}
            title={t('grid.save.openTitle')}
            permission="content.read"
          />
        )}
        {list.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">{t('grid.save.none')}</p>
        )}
        <ul className="max-h-72 space-y-1 overflow-auto">
          {list.data?.map((item) => (
            <li key={item.id}>
              <button
                type="button"
                className="w-full rounded px-2 py-1.5 text-left text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                disabled={open.isPending}
                onClick={() => {
                  open.mutate(item.id)
                }}
              >
                {item.name}
              </button>
            </li>
          ))}
        </ul>
        {open.isError && (
          <p role="alert" className="text-sm text-destructive">
            {open.error.message}
          </p>
        )}
      </DialogContent>
    </Dialog>
  )
}
