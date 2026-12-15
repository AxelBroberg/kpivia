import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { RefreshCw } from 'lucide-react'

import { versionQueryOptions } from '@/api/queries'
import { Button } from '@/components/ui/button'

export const Route = createFileRoute('/')({
  component: HomePage,
})

function HomePage() {
  const version = useQuery(versionQueryOptions)

  return (
    <section aria-labelledby="home-title" className="space-y-6">
      <div className="space-y-2">
        <h1 id="home-title" className="text-3xl font-semibold tracking-tight">
          Welcome to Kpivia
        </h1>
        <p className="text-muted-foreground">Self-hosted business intelligence.</p>
      </div>

      <div className="flex items-center gap-4 rounded-lg border p-4">
        <div className="flex-1" aria-live="polite">
          <h2 className="text-sm font-medium">Server</h2>
          {version.isPending ? (
            <p className="text-sm text-muted-foreground">Checking server version…</p>
          ) : version.isError ? (
            <p role="alert" className="text-sm text-destructive">
              Could not reach the server: {version.error.message}
            </p>
          ) : (
            <p className="text-sm text-muted-foreground">
              Version <span data-testid="server-version">{version.data.version}</span> (commit{' '}
              {version.data.commit.slice(0, 12)})
            </p>
          )}
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void version.refetch()}
          disabled={version.isFetching}
        >
          <RefreshCw aria-hidden="true" className={version.isFetching ? 'animate-spin' : ''} />
          Refresh
        </Button>
      </div>
    </section>
  )
}
