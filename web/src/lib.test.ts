import { describe, expect, it } from 'vitest'
import type { Entry } from './api'
import { breadcrumbs, formatSize, parentOf, tildify } from './format'
import { insideSelected, setSelected, totalSize, type Selection } from './selection'

const entry = (path: string, size = 1, reason = ''): Entry => ({
  path,
  name: path,
  kind: 'dir',
  size,
  files: 1,
  modified: 0,
  denied: false,
  cloud: false,
  protected: reason,
})
const empty: Selection = new Map()

describe('selection', () => {
  it('folds entries into a selected folder, so nothing is counted twice', () => {
    let s = setSelected(empty, [entry('/a/b', 5), entry('/ab', 2)], true)
    s = setSelected(s, [entry('/a', 10)], true)
    expect([...s.keys()].sort()).toEqual(['/a', '/ab'])
    expect(totalSize(s)).toBe(12)
    expect(insideSelected('/a/b/c', s)).toBe(true)
    expect(setSelected(s, [entry('/a/b', 5)], true).size).toBe(2)
  })
  it('never selects protected entries', () => {
    expect(setSelected(empty, [entry('/System', 1, 'Part of macOS')], true).size).toBe(0)
  })
  it('deselects', () => {
    const s = setSelected(empty, [entry('/a'), entry('/b')], true)
    expect([...setSelected(s, [entry('/a')], false).keys()]).toEqual(['/b'])
  })
})

describe('format', () => {
  it('formats sizes like Finder', () => {
    expect([0, 1, 999, 1000, 1_550_000, 999_960, 123_400_000_000].map(formatSize)).toEqual([
      '0 bytes',
      '1 byte',
      '999 bytes',
      '1.0 KB',
      '1.6 MB',
      '1.0 MB',
      '123 GB',
    ])
  })
  it('splits paths', () => {
    expect(parentOf('/a')).toBe('/')
    expect(parentOf('/a/b')).toBe('/a')
    expect(tildify('/Users/me2/x', '/Users/me')).toBe('/Users/me2/x')
    expect(tildify('/Users/me/x', '/Users/me')).toBe('~/x')
    expect(breadcrumbs('/', '/a/b').map((c) => c.path)).toEqual(['/', '/a', '/a/b'])
    expect(breadcrumbs('/r/s', '/r/s/t').map((c) => c.path)).toEqual(['/r/s', '/r/s/t'])
    expect(breadcrumbs('/r/s', '/r/s')).toHaveLength(1)
  })
})
