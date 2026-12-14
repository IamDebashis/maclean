import { useRef } from 'react'
import {
  ArrowDownIcon,
  ArrowUpIcon,
  CornerUpRightIcon,
  FileIcon,
  FileQuestionMarkIcon,
  FolderIcon,
  LockIcon,
  Trash2Icon,
  type LucideIcon,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Progress } from '@/components/ui/progress'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import type { Entry, Listing, Query, SortKey } from './api'
import { formatCount, formatDate, formatSize, parentOf, tildify } from './format'
import { insideSelected, type Selection } from './selection'

const KIND_ICONS: Record<Entry['kind'], LucideIcon> = {
  dir: FolderIcon,
  file: FileIcon,
  symlink: CornerUpRightIcon,
  other: FileQuestionMarkIcon,
}

type Props = {
  listing: Listing
  query: Query
  home: string
  selection: Selection
  onSort: (key: SortKey) => void
  onOpen: (path: string) => void
  onSelect: (entries: Entry[], selected: boolean) => void
  onDelete: (entry: Entry) => void
}

export function EntryTable({ listing, query, home, selection, onSort, onOpen, onSelect, onDelete }: Props) {
  const { entries, parent } = listing
  const anchor = useRef<string>(undefined) // Last clicked row, for shift-click.
  const shift = useRef(false)
  const flat = query.view === 'files'

  const selectable = entries.filter((e) => !e.protected && !insideSelected(e.path, selection))
  const selectedCount = selectable.filter((e) => selection.has(e.path)).length

  const toggle = (entry: Entry, selected: boolean) => {
    const to = entries.indexOf(entry)
    const from = shift.current ? entries.findIndex((e) => e.path === anchor.current) : -1
    anchor.current = entry.path
    onSelect(from < 0 ? [entry] : entries.slice(Math.min(from, to), Math.max(from, to) + 1), selected)
  }

  const header = (key: SortKey, label: string, className = '', alignRight = false) => {
    const active = query.sort === key
    const Arrow = query.order === 'asc' ? ArrowUpIcon : ArrowDownIcon
    return (
      <TableHead
        className={cn(alignRight && 'text-right', className)}
        aria-sort={active ? (query.order === 'asc' ? 'ascending' : 'descending') : undefined}
      >
        {/* The negative margin lines the label up with the cells below. */}
        <Button variant="ghost" size="sm" className={alignRight ? '-mr-2.5' : '-ml-2.5'} onClick={() => onSort(key)}>
          {active && alignRight && <Arrow data-icon="inline-start" />}
          {label}
          {active && !alignRight && <Arrow data-icon="inline-end" />}
        </Button>
      </TableHead>
    )
  }

  return (
    <Table className="table-fixed">
      <TableHeader className="sticky top-0 z-10 bg-background shadow-[inset_0_-1px_var(--border)] [&_tr]:border-b-0">
        <TableRow className="hover:bg-transparent">
          <TableHead className="w-12 pl-5">
            <Checkbox
              aria-label="Select all"
              disabled={selectable.length === 0}
              checked={selectable.length > 0 && selectedCount === selectable.length}
              indeterminate={selectedCount > 0 && selectedCount < selectable.length}
              onCheckedChange={(checked) => onSelect(selectable, checked)}
            />
          </TableHead>
          {header('name', 'Name')}
          {header('size', 'Size', 'w-24 md:w-60', true)}
          {!flat && header('files', 'Files', 'hidden w-28 md:table-cell', true)}
          {header('modified', 'Modified', 'hidden w-36 pl-8 md:table-cell')}
          <TableHead className="w-14 pr-4">
            <span className="sr-only">Delete</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {entries.map((e) => {
          const inherited = insideSelected(e.path, selection)
          const selected = inherited || selection.has(e.path)
          const share = parent.size > 0 ? (e.size / parent.size) * 100 : 0
          const KindIcon = KIND_ICONS[e.kind]
          return (
            <TableRow key={e.path} data-state={selected ? 'selected' : undefined}>
              <TableCell className="pl-5">
                {e.protected ? (
                  <span title={e.protected} role="img" aria-label={`Protected: ${e.protected}`}>
                    <LockIcon className="size-4 text-muted-foreground" />
                  </span>
                ) : (
                  <Checkbox
                    aria-label={`Select ${e.name}`}
                    title={inherited ? 'Its folder is selected' : undefined}
                    disabled={inherited}
                    checked={selected}
                    onClickCapture={(ev) => {
                      shift.current = ev.shiftKey
                    }}
                    onCheckedChange={(checked) => toggle(e, checked)}
                  />
                )}
              </TableCell>
              <TableCell>
                <div className="flex items-center gap-2">
                  <KindIcon
                    className={cn('size-4 shrink-0', e.kind === 'dir' ? 'text-foreground' : 'text-muted-foreground')}
                  />
                  <div className="flex min-w-0 flex-col items-start">
                    {e.kind === 'dir' ? (
                      <button
                        type="button"
                        className="max-w-full cursor-pointer truncate rounded-sm font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
                        title={e.path}
                        onClick={() => onOpen(e.path)}
                      >
                        {e.name}
                      </button>
                    ) : (
                      <span className="max-w-full truncate" title={e.path}>
                        {e.name}
                      </span>
                    )}
                    {flat && (
                      <span className="max-w-full truncate text-xs text-muted-foreground">
                        {tildify(parentOf(e.path), home)}
                      </span>
                    )}
                  </div>
                  {e.denied && <Badge variant="outline">Not readable</Badge>}
                  {e.cloud && <Badge variant="outline">In iCloud only</Badge>}
                </div>
              </TableCell>
              <TableCell className="tabular-nums">
                <div className="flex items-center justify-end gap-3" title={`${share.toFixed(1)}% of ${parent.name}`}>
                  <Progress
                    className="hidden flex-1 md:flex"
                    value={share}
                    aria-label={`Share of ${parent.name}`}
                  />
                  <span className="w-20 text-right">{formatSize(e.size)}</span>
                </div>
              </TableCell>
              {!flat && (
                <TableCell className="hidden text-right text-muted-foreground tabular-nums md:table-cell">
                  {e.kind === 'dir' ? formatCount(e.files) : ''}
                </TableCell>
              )}
              <TableCell className="hidden pl-8 text-muted-foreground tabular-nums md:table-cell">
                {formatDate(e.modified)}
              </TableCell>
              <TableCell className="pr-4 text-right">
                {!e.protected && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Delete ${e.name}`}
                    title="Delete"
                    onClick={() => onDelete(e)}
                  >
                    <Trash2Icon />
                  </Button>
                )}
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
