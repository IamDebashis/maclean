import { useEffect, useState } from 'react'
import {
  AppWindowIcon,
  ArrowLeftIcon,
  DownloadIcon,
  FolderIcon,
  HardDriveIcon,
  HouseIcon,
  PackageIcon,
  UnplugIcon,
  type LucideIcon,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Field, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Item, ItemActions, ItemContent, ItemGroup, ItemMedia, ItemTitle } from '@/components/ui/item'
import { Spinner } from '@/components/ui/spinner'
import { api, messageOf, type Info, type ScanStatus } from './api'
import { Browser } from './Browser'
import { formatCount, formatSize, tildify } from './format'

const POLL_MS = 200

const PLACE_ICONS: Record<string, LucideIcon> = {
  Home: HouseIcon,
  Downloads: DownloadIcon,
  'App caches': PackageIcon,
  Applications: AppWindowIcon,
  'Whole disk': HardDriveIcon,
}

export default function App() {
  const [info, setInfo] = useState<Info>()
  const [status, setStatus] = useState<ScanStatus>()
  const [fatal, setFatal] = useState('')
  const [error, setError] = useState('')
  const [choosing, setChoosing] = useState(false) // Picking another folder.

  useEffect(() => {
    let stale = false
    const load = async () => {
      const [nextInfo, current] = await Promise.all([api.info(), api.scanStatus()])
      // Scan a folder given on the command line once, not on every reload.
      const next =
        nextInfo.autoScan && current.state === 'idle' ? await api.startScan(nextInfo.startPath) : current
      if (stale) return
      setInfo(nextInfo)
      setStatus(next)
    }
    load().catch((err) => !stale && setFatal(messageOf(err)))
    return () => {
      stale = true
    }
  }, [])

  // Every response is a new status object, which schedules the next poll.
  useEffect(() => {
    if (status?.state !== 'scanning') return
    let stale = false
    const timer = setTimeout(() => {
      api.scanStatus().then(
        (next) => !stale && setStatus(next),
        (err) => !stale && setFatal(messageOf(err)),
      )
    }, POLL_MS)
    return () => {
      stale = true
      clearTimeout(timer)
    }
  }, [status])

  const run = (action: Promise<ScanStatus>) => {
    setError('')
    action.then(
      (next) => {
        setStatus(next)
        setChoosing(false)
      },
      (err) => setError(messageOf(err)),
    )
  }

  if (fatal) {
    return (
      <main className="flex min-h-dvh">
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <UnplugIcon />
            </EmptyMedia>
            <EmptyTitle>Maclean is disconnected</EmptyTitle>
            <EmptyDescription>{fatal}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      </main>
    )
  }
  if (!info || !status) return null

  if (status.state === 'scanning') {
    return (
      <main className="flex min-h-dvh" aria-busy="true">
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Spinner />
            </EmptyMedia>
            <EmptyTitle className="tabular-nums">{formatSize(status.bytes)}</EmptyTitle>
            <EmptyDescription className="tabular-nums">
              {formatCount(status.files)} files in {(status.elapsedMs / 1000).toFixed(1)} s
            </EmptyDescription>
            <EmptyDescription className="wrap-anywhere">Scanning {tildify(status.root, info.home)}</EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button variant="outline" onClick={() => run(api.cancelScan())}>
              Cancel
            </Button>
          </EmptyContent>
        </Empty>
      </main>
    )
  }

  const picker = (
    <main className="mx-auto flex min-h-dvh w-full max-w-xl flex-col justify-center gap-6 p-6">
      {choosing && (
        <Button
          variant="outline"
          className="self-start"
          onClick={() => {
            setError('')
            setChoosing(false)
          }}
        >
          <ArrowLeftIcon data-icon="inline-start" />
          Back
        </Button>
      )}
      <div className="flex flex-col gap-1.5">
        <h1 className="text-2xl font-semibold tracking-tight text-balance">See what is using your disk</h1>
        <p className="text-sm text-muted-foreground">
          Pick a folder to measure. Nothing is deleted until you select it and confirm.
        </p>
      </div>

      <ScanForm
        initial={status.root || info.startPath}
        error={error || status.error}
        onScan={(path) => run(api.startScan(path))}
      />

      <ItemGroup className="gap-2" role="group" aria-label="Common folders">
        {info.places.map((p) => {
          const PlaceIcon = PLACE_ICONS[p.name] ?? FolderIcon
          return (
            <Item
              key={p.path}
              variant="outline"
              className="cursor-pointer hover:bg-muted"
              render={<button type="button" onClick={() => run(api.startScan(p.path))} />}
            >
              <ItemMedia variant="icon">
                <PlaceIcon />
              </ItemMedia>
              <ItemContent>
                <ItemTitle>{p.name}</ItemTitle>
              </ItemContent>
              <ItemActions className="text-muted-foreground">{tildify(p.path, info.home)}</ItemActions>
            </Item>
          )
        })}
      </ItemGroup>
    </main>
  )

  if (status.state !== 'ready') return picker
  return (
    <>
      {/* Stays mounted behind the picker, to keep the selection and the folder. */}
      <div hidden={choosing}>
        <Browser
          key={status.root}
          info={info}
          status={status}
          error={error}
          onStatus={setStatus}
          onScan={(path) => run(api.startScan(path))}
          onChoose={() => setChoosing(true)}
        />
      </div>
      {choosing && picker}
    </>
  )
}

type ScanFormProps = { initial: string; error: string; onScan: (path: string) => void }

function ScanForm({ initial, error, onScan }: ScanFormProps) {
  const [path, setPath] = useState(initial)
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        onScan(path.trim())
      }}
    >
      <Field data-invalid={error ? true : undefined}>
        <FieldLabel htmlFor="scan-path">Folder to scan</FieldLabel>
        <div className="flex gap-2">
          <Input
            id="scan-path"
            value={path}
            onChange={(e) => setPath(e.target.value)}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? 'scan-error' : undefined}
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
          />
          <Button type="submit" disabled={!path.trim()}>
            Scan
          </Button>
        </div>
        {error && <FieldError id="scan-error">{error}</FieldError>}
      </Field>
    </form>
  )
}
