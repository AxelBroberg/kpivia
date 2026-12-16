// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useEffect, useState } from 'react'

import { QuestionCardBody } from '@/components/dashboard/question-card'

export const Route = createFileRoute('/embed/questions/$questionId')({
  component: EmbeddedQuestion,
})

/** A single question or KPI tile, filling the frame. */
function EmbeddedQuestion() {
  const { questionId } = Route.useParams()
  const [height, setHeight] = useState(() => globalThis.innerHeight)
  useEffect(() => {
    const onResize = () => {
      setHeight(globalThis.innerHeight)
    }
    globalThis.addEventListener('resize', onResize)
    return () => {
      globalThis.removeEventListener('resize', onResize)
    }
  }, [])
  return (
    <div style={{ height: Math.max(120, height - 40) }}>
      <QuestionCardBody
        questionId={questionId}
        height={Math.max(120, height - 40)}
        filters={[]}
        values={{}}
        stored
      />
    </div>
  )
}
