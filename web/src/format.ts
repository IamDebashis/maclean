const UNITS = ['bytes', 'KB', 'MB', 'GB', 'TB', 'PB']

/** Formats bytes in powers of 1000, like Finder does. */
export function formatSize(bytes: number): string {
  let value = bytes
  let unit = 0
  while (unit < UNITS.length - 1 && Math.round(value * 10) / 10 >= 1000) {
    value /= 1000
    unit++
  }
  if (unit === 0) return bytes === 1 ? '1 byte' : `${bytes} bytes`
  return `${value.toFixed(value < 100 ? 1 : 0)} ${UNITS[unit]}`
}

export const formatSeconds = (ms: number): string =>
  ms < 100 ? 'under 0.1 s' : `${(ms / 1000).toFixed(1)} s`

const numbers = new Intl.NumberFormat('en-US')
export const formatCount = (n: number): string => numbers.format(n)

export const plural = (n: number, one: string, many = `${one}s`): string =>
  `${formatCount(n)} ${n === 1 ? one : many}`

const dates = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
export const formatDate = (unixSeconds: number): string => dates.format(unixSeconds * 1000)

/** Shortens the home folder to ~. */
export function tildify(path: string, home: string): string {
  if (path === home) return '~'
  return path.startsWith(`${home}/`) ? `~${path.slice(home.length)}` : path
}

export function parentOf(path: string): string {
  return path.slice(0, path.lastIndexOf('/')) || '/'
}

/** The folders from root down to path, both included. */
export function breadcrumbs(root: string, path: string): { name: string; path: string }[] {
  const crumbs = [{ name: root, path: root }]
  const prefix = root === '/' ? '/' : `${root}/`
  if (!path.startsWith(prefix)) return crumbs
  let current = prefix
  for (const name of path.slice(prefix.length).split('/').filter(Boolean)) {
    crumbs.push({ name, path: current + name })
    current += `${name}/`
  }
  return crumbs
}
