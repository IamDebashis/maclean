import type { Entry } from './api'
import { parentOf } from './format'

/** Selected entries by path. It survives moving between folders. */
export type Selection = ReadonlyMap<string, Entry>

/** Whether a folder above path is selected, which selects path as well. */
export function insideSelected(path: string, selection: Selection): boolean {
  for (let p = path; p !== '/'; ) {
    p = parentOf(p)
    if (selection.has(p)) return true
  }
  return false
}

export function setSelected(selection: Selection, entries: Entry[], selected: boolean): Selection {
  const next = new Map(selection)
  for (const e of entries) {
    if (!selected) next.delete(e.path)
    else if (!e.protected && !insideSelected(e.path, next)) next.set(e.path, e)
  }
  if (!selected) return next
  // A folder that was just selected replaces anything selected inside it.
  for (const path of next.keys()) if (insideSelected(path, next)) next.delete(path)
  return next
}

export function totalSize(selection: Selection): number {
  let sum = 0
  for (const e of selection.values()) sum += e.size
  return sum
}
