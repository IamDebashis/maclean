import { useState } from 'react'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Field, FieldContent, FieldDescription, FieldError, FieldLabel, FieldTitle } from '@/components/ui/field'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Spinner } from '@/components/ui/spinner'
import { messageOf, type DeleteMode, type Entry } from './api'
import { formatSize, plural, tildify } from './format'

const MODES: { mode: DeleteMode; title: string; description: string }[] = [
  {
    mode: 'trash',
    title: 'Move to Trash',
    description: 'You can restore it. Space is freed when you empty the Trash.',
  },
  {
    mode: 'permanent',
    title: 'Delete permanently',
    description: 'Frees the space now. This cannot be undone.',
  },
]

type Props = {
  entries: Entry[]
  home: string
  onCancel: () => void
  onConfirm: (mode: DeleteMode) => Promise<void>
}

export function DeleteDialog({ entries, home, onCancel, onConfirm }: Props) {
  const [mode, setMode] = useState<DeleteMode>('trash')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const size = formatSize(entries.reduce((sum, e) => sum + e.size, 0))
  const what = entries.length === 1 ? `"${entries[0].name}"` : plural(entries.length, 'item')
  const inCloud = entries.some((e) => e.cloud)

  const confirm = async () => {
    setBusy(true)
    setError('')
    try {
      await onConfirm(mode)
    } catch (err) {
      setError(messageOf(err))
      setBusy(false)
    }
  }

  return (
    <AlertDialog open onOpenChange={(open) => !open && !busy && onCancel()}>
      <AlertDialogContent className="data-[size=default]:max-w-[calc(100%-2rem)] data-[size=default]:sm:max-w-lg">
        <AlertDialogHeader>
          <AlertDialogTitle className="wrap-anywhere">Delete {what}?</AlertDialogTitle>
          <AlertDialogDescription>
            {size} in total.{inCloud && ' Items in iCloud are removed from all your devices.'}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <ul className="max-h-48 min-w-0 divide-y overflow-y-auto rounded-lg border text-sm">
          {entries
            .toSorted((a, b) => b.size - a.size)
            .map((e) => (
              <li key={e.path} className="flex justify-between gap-4 px-3 py-2">
                <span className="min-w-0 wrap-anywhere">{tildify(e.path, home)}</span>
                <span className="shrink-0 text-muted-foreground tabular-nums">{formatSize(e.size)}</span>
              </li>
            ))}
        </ul>

        <RadioGroup
          aria-label="How to delete"
          value={mode}
          onValueChange={(value) => setMode(value as DeleteMode)}
          disabled={busy}
        >
          {MODES.map((m) => (
            <FieldLabel key={m.mode} htmlFor={`mode-${m.mode}`}>
              <Field orientation="horizontal" data-disabled={busy || undefined}>
                <FieldContent>
                  <FieldTitle>{m.title}</FieldTitle>
                  <FieldDescription>{m.description}</FieldDescription>
                </FieldContent>
                <RadioGroupItem id={`mode-${m.mode}`} value={m.mode} />
              </Field>
            </FieldLabel>
          ))}
        </RadioGroup>

        {error && <FieldError>{error}</FieldError>}

        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
          <AlertDialogAction variant="destructive" disabled={busy} onClick={confirm}>
            {busy && <Spinner data-icon="inline-start" />}
            {busy ? 'Deleting' : mode === 'trash' ? 'Move to Trash' : 'Delete permanently'}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
