import { Fragment, useEffect, useRef, useState } from 'react'
import { ArrowLeftIcon, CircleAlertIcon, CircleCheckIcon, FolderOpenIcon, RotateCwIcon, SearchIcon, TriangleAlertIcon, XIcon } from 'lucide-react'
import { Alert, AlertAction, AlertDescription, AlertTitle } from '@/components/ui/alert'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import {
  api,
  messageOf,
  type DeleteMode,
  type DeleteResult,
  type Entry,
  type Info,
  type Listing,
  type Query,
  type ScanStatus,
  type SortKey,
  type View,
} from './api'
import { DeleteDialog } from './DeleteDialog'
import { EntryTable } from './EntryTable'
import { breadcrumbs, formatCount, formatSeconds, formatSize, plural, tildify } from './format'
import { setSelected, totalSize, type Selection } from './selection'

const PAGE = 200

type Notice = { mode: DeleteMode; results: DeleteResult[] }

type Props = {
  info: Info
  status: ScanStatus
  error: string
  onStatus: (status: ScanStatus) => void
  onScan: (path: string) => void
  onChoose: () => void
}

export function Browser({ info, status, error, onStatus, onScan, onChoose }: Props) {
  const [query, setQuery] = useState<Query>({
    path: status.root,
    view: 'folder',
    sort: 'size',
    order: 'desc',
    q: '',
    limit: PAGE,
  })
  const [trail, setTrail] = useState<Query[]>([]) // Earlier folders, for Back.
  const [listing, setListing] = useState<Listing>()
  const [listError, setListError] = useState('')
  const [revision, setRevision] = useState(0) // Bumped to load the list again.
  const [selection, setSelection] = useState<Selection>(new Map())
  const [pending, setPending] = useState<Entry[]>() // Waiting for confirmation.
  const [notice, setNotice] = useState<Notice>()
  const scroller = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const abort = new AbortController()
    api.entries(query, abort.signal).then(
      (next) => {
        setListing(next)
        setListError('')
      },
      (err) => !abort.signal.aborted && setListError(messageOf(err)),
    )
    return () => abort.abort()
  }, [query, revision])

  const update = (change: Partial<Query>) => {
    setQuery((q) => ({ ...q, limit: PAGE, ...change }))
    scroller.current?.scrollTo(0, 0)
  }

  const open = (path: string) => {
    setTrail((t) => [...t, query])
    update({ path, q: '' })
  }

  const back = () => {
    // Deleting a visited folder can leave the current one at the end of the trail.
    const i = trail.findLastIndex((q) => q.path !== query.path)
    if (i < 0) return onChoose()
    setTrail(trail.slice(0, i))
    update(trail[i])
  }

  const sortBy = (sort: SortKey) =>
    update({
      sort,
      order: query.sort === sort ? (query.order === 'asc' ? 'desc' : 'asc') : sort === 'name' ? 'asc' : 'desc',
    })

  const remove = async (mode: DeleteMode, entries: Entry[]) => {
    const { results, scan } = await api.remove(
      mode,
      entries.map((e) => e.path),
    )
    const gone = results.filter((r) => !r.error).map((r) => r.path)
    const isGone = (path: string) => gone.some((p) => path === p || path.startsWith(`${p}/`))
    setTrail((t) => t.filter((q) => !isGone(q.path)))
    setSelection((s) => {
      const next = new Map(s)
      for (const selected of s.keys()) {
        if (isGone(selected)) next.delete(selected)
      }
      return next
    })
    setNotice({ mode, results })
    setPending(undefined)
    setRevision((r) => r + 1)
    onStatus(scan)
  }

  const crumbs = breadcrumbs(status.root, query.path)
  // The line at the top already shows the size of the scanned folder. While
  // another folder loads, the listing still describes the previous one.
  const folder = query.path !== status.root && listing?.parent.path === query.path ? listing.parent : undefined

  return (
    <div className="flex h-dvh flex-col">
      <header className="flex flex-col gap-3 px-5 pt-4 pb-3">
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <p className="text-sm text-muted-foreground">
            <strong className="text-xl font-semibold tracking-tight text-foreground">{formatSize(status.bytes)}</strong>{' '}
            in {plural(status.files, 'file')}, scanned in {formatSeconds(status.elapsedMs)}
          </p>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => onScan(status.root)}>
              <RotateCwIcon data-icon="inline-start" />
              Scan again
            </Button>
            <Button variant="outline" onClick={onChoose}>
              <FolderOpenIcon data-icon="inline-start" />
              Choose folder
            </Button>
          </div>
        </div>

        <div className="flex items-center gap-3">
          <Button variant="outline" onClick={back}>
            <ArrowLeftIcon data-icon="inline-start" />
            Back
          </Button>
          <Breadcrumb className="min-w-0">
            <BreadcrumbList>
              {crumbs.map((c, i) => {
                const name = i === 0 ? tildify(c.name, info.home) : c.name
                return (
                  <Fragment key={c.path}>
                    {i > 0 && <BreadcrumbSeparator />}
                    <BreadcrumbItem>
                      {i === crumbs.length - 1 ? (
                        <BreadcrumbPage className="wrap-anywhere">{name}</BreadcrumbPage>
                      ) : (
                        <BreadcrumbLink
                          className="cursor-pointer text-left wrap-anywhere"
                          render={<button type="button" onClick={() => open(c.path)} />}
                        >
                          {name}
                        </BreadcrumbLink>
                      )}
                    </BreadcrumbItem>
                  </Fragment>
                )
              })}
            </BreadcrumbList>
          </Breadcrumb>
          {folder && (
            <p className="ml-auto shrink-0 text-sm text-muted-foreground tabular-nums">
              <strong className="font-semibold text-foreground">{formatSize(folder.size)}</strong>
              <span className="hidden sm:inline"> in {plural(folder.files, 'file')}</span>
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <ToggleGroup
            variant="outline"
            spacing={0}
            aria-label="View"
            value={[query.view]}
            onValueChange={([view]) => {
              // Clicking the active item clears the group. Keep it instead.
              if (view) update({ view: view as View, sort: 'size', order: 'desc' })
            }}
          >
            <ToggleGroupItem value="folder">This folder</ToggleGroupItem>
            <ToggleGroupItem value="files">All files inside</ToggleGroupItem>
          </ToggleGroup>
          <InputGroup className="min-w-48 flex-1 sm:max-w-60">
            <InputGroupInput
              type="search"
              placeholder="Filter by name"
              aria-label="Filter by name"
              value={query.q}
              onChange={(e) => update({ q: e.target.value })}
              spellCheck={false}
            />
            <InputGroupAddon>
              <SearchIcon />
            </InputGroupAddon>
          </InputGroup>
          {listing && (
            <span className="text-sm text-muted-foreground tabular-nums">{plural(listing.total, 'item')}</span>
          )}
        </div>
      </header>

      <div className="flex flex-col gap-2 px-5 pb-3 empty:hidden">
        {error && (
          <Alert variant="destructive">
            <CircleAlertIcon />
            <AlertTitle>{error}</AlertTitle>
          </Alert>
        )}
        {status.denied > 0 && (
          <Alert role="note">
            <TriangleAlertIcon />
            <AlertTitle>{plural(status.denied, 'folder')} could not be read, so some sizes are too low</AlertTitle>
            <AlertDescription>
              To include them, give your terminal Full Disk Access in System Settings &gt; Privacy &amp; Security, then
              restart Maclean.
            </AlertDescription>
          </Alert>
        )}
        {notice && <NoticeAlert notice={notice} home={info.home} onClose={() => setNotice(undefined)} />}
      </div>

      {/* This element scrolls instead of the table's own container, so that the
          table header can stick to it. */}
      <div
        ref={scroller}
        className="flex min-h-0 flex-1 flex-col overflow-y-auto border-t *:data-[slot=table-container]:overflow-visible"
      >
        {listError ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <CircleAlertIcon />
              </EmptyMedia>
              <EmptyTitle>The list could not be loaded</EmptyTitle>
              <EmptyDescription role="alert">{listError}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          listing && (
            <>
              <EntryTable
                listing={listing}
                query={query}
                home={info.home}
                selection={selection}
                onSort={sortBy}
                onOpen={open}
                onSelect={(entries, selected) => setSelection((s) => setSelected(s, entries, selected))}
                onDelete={(entry) => setPending([entry])}
              />
              {listing.entries.length === 0 && (
                <Empty>
                  <EmptyHeader>
                    <EmptyMedia variant="icon">{query.q ? <SearchIcon /> : <FolderOpenIcon />}</EmptyMedia>
                    <EmptyTitle>
                      {query.q
                        ? `Nothing here matches "${query.q}"`
                        : listing.parent.denied
                          ? 'This folder could not be read'
                          : 'This folder is empty'}
                    </EmptyTitle>
                  </EmptyHeader>
                </Empty>
              )}
              {listing.entries.length < listing.total && (
                <div className="flex items-center justify-center gap-3 border-t px-5 py-4">
                  <Button variant="outline" onClick={() => setQuery((q) => ({ ...q, limit: q.limit + 5 * PAGE }))}>
                    Show more
                  </Button>
                  <span className="text-sm text-muted-foreground tabular-nums">
                    Showing {formatCount(listing.entries.length)} of {formatCount(listing.total)}
                  </span>
                </div>
              )}
            </>
          )
        )}
      </div>

      {selection.size > 0 && (
        <footer className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t bg-muted/50 px-5 py-3">
          <p className="text-sm text-muted-foreground">
            <strong className="font-semibold text-foreground">{formatSize(totalSize(selection))}</strong> in{' '}
            {plural(selection.size, 'selected item')}
          </p>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setSelection(new Map())}>
              Clear selection
            </Button>
            <Button variant="destructive" onClick={() => setPending([...selection.values()])}>
              Delete selected
            </Button>
          </div>
        </footer>
      )}

      {pending && (
        <DeleteDialog
          entries={pending}
          home={info.home}
          onCancel={() => setPending(undefined)}
          onConfirm={(mode) => remove(mode, pending)}
        />
      )}
    </div>
  )
}

function NoticeAlert({ notice, home, onClose }: { notice: Notice; home: string; onClose: () => void }) {
  const done = notice.results.filter((r) => !r.error)
  const failed = notice.results.filter((r) => r.error)
  const size = formatSize(notice.results.reduce((sum, r) => sum + r.size, 0))
  const items = plural(done.length, 'item')
  return (
    <Alert role="status">
      {failed.length > 0 ? <CircleAlertIcon /> : <CircleCheckIcon />}
      <AlertTitle>
        {done.length === 0
          ? 'Nothing was deleted'
          : notice.mode === 'trash'
            ? `Moved ${items} (${size}) to the Trash`
            : `Deleted ${items} and freed ${size}`}
      </AlertTitle>
      {(failed.length > 0 || notice.mode === 'trash') && (
        <AlertDescription>
          {done.length > 0 && notice.mode === 'trash' && <div>Empty the Trash to free the space.</div>}
          {failed.length > 0 && (
            <>
              <div>{plural(failed.length, 'item')} could not be deleted:</div>
              <ul className="max-h-32 overflow-y-auto">
                {failed.map((r) => (
                  <li key={r.path} className="wrap-anywhere">
                    <span className="text-foreground">{tildify(r.path, home)}</span>: {r.error}
                  </li>
                ))}
              </ul>
            </>
          )}
        </AlertDescription>
      )}
      <AlertAction>
        <Button variant="ghost" size="icon-xs" aria-label="Dismiss" onClick={onClose}>
          <XIcon />
        </Button>
      </AlertAction>
    </Alert>
  )
}
