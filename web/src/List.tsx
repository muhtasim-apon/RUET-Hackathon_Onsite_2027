import { useState, type ReactNode } from 'react'
import { Icon, Letterhead, printPage, State } from './ui'
import { dayOf } from './words'

export type Column<T> = { name: string; cell: (row: T) => ReactNode; by?: (row: T) => string | number; num?: boolean }
type Props<T> = {
  id: string; title: string; intro?: ReactNode; action?: ReactNode; empty: string
  rows: T[] | null | undefined; error?: { message: string } | null
  rowKey: (row: T) => string
  text: (row: T) => string // what the search looks through
  columns: Column<T>[]
  tabs?: [string, (row: T) => boolean][] // quick views, the first one is "All"
  choices?: [string, (row: T) => string | string[]][] // one select for each; its options come from the rows
  when?: (row: T) => string | null
  amount?: [string, (row: T) => number]
  graphs?: (shown: T[], all: T[]) => ReactNode // drawn from the rows that fit the filters
  open: (row: T, close: () => void) => ReactNode
}
type View = { words: string; tab: string; picks: Record<string, string>; from: string; to: string; min: string; max: string; sort: string; down: boolean }

const fresh: View = { words: '', tab: 'All', picks: {}, from: '', to: '', min: '', max: '', sort: '', down: false }
const views = new Map<string, View>() // so that coming back to a list shows it as it was left
const PAGE = 50

/** Sets the filters a list opens with. */
export const preset = (id: string, view: Partial<View>) => void views.set(id, { ...fresh, ...view })
export const forgetFilters = () => views.clear()

const list = (v: string | string[]) => (Array.isArray(v) ? v : [v]).filter(Boolean)

/** A table with search, filters, sorting and a pop-up for each row. On a phone each row becomes a card. */
export function List<T>({ id, title, intro, action, empty, rows, error, rowKey, text, columns, tabs, choices = [], when, amount, graphs, open }: Props<T>) {
  const [view, setView] = useState<View>(views.get(id) ?? fresh)
  const [more, setMore] = useState(false)
  const [limit, setLimit] = useState(PAGE)
  const [opened, setOpened] = useState('')
  const [wide] = useState(() => matchMedia('(min-width: 861px)').matches) // on a phone the graphs start folded
  const change = (part: Partial<View>) => { const next = { ...view, ...part }; views.set(id, next); setView(next); setLimit(PAGE) }

  // a restarted Test Runner uses the same run names again, so two rows can look the same
  const keys = new Map<T, string>()
  const seen = new Map<string, number>()
  rows?.forEach((r) => { const k = rowKey(r), n = seen.get(k) ?? 0; seen.set(k, n + 1); keys.set(r, n ? `${k}#${n}` : k) })

  const words = view.words.toLowerCase().split(/\s+/).filter(Boolean)
  const column = columns.find((c) => c.name === view.sort)
  const rest = rows?.filter((r) => {
    const all = words.length ? text(r).toLowerCase() : ''
    const day = when ? dayOf(when(r)) : ''
    const sum = amount ? amount[1](r) : 0
    return words.every((w) => all.includes(w))
      && choices.every(([name, of]) => !view.picks[name] || list(of(r)).includes(view.picks[name]))
      && (!view.from || day >= view.from) && (!view.to || (day !== '' && day <= view.to))
      && (!view.min || sum >= Number(view.min)) && (!view.max || sum <= Number(view.max))
  })
  const test = tabs?.find(([name]) => name === view.tab)?.[1]
  const found = test ? rest?.filter(test) : rest
  if (found && column?.by) {
    const by = column.by
    found.sort((a, b) => { const x = by(a), y = by(b); return (x < y ? -1 : x > y ? 1 : 0) * (view.down ? -1 : 1) })
  }

  const active: [string, Partial<View>][] = [
    ...Object.entries(view.picks).filter(([, v]) => v).map(([k, v]): [string, Partial<View>] => [`${k}: ${v}`, { picks: { ...view.picks, [k]: '' } }]),
    ...(view.from ? [[`From ${view.from}`, { from: '' }] as [string, Partial<View>]] : []),
    ...(view.to ? [[`Until ${view.to}`, { to: '' }] as [string, Partial<View>]] : []),
    ...(view.min ? [[`At least ${Number(view.min).toLocaleString('en-US')} Tk`, { min: '' }] as [string, Partial<View>]] : []),
    ...(view.max ? [[`At most ${Number(view.max).toLocaleString('en-US')} Tk`, { max: '' }] as [string, Partial<View>]] : []),
  ]
  const narrowed = active.length > 0 || words.length > 0 || view.tab !== 'All'
  const row = opened ? rows?.find((r) => keys.get(r) === opened) : undefined
  const sortBy = (c: Column<T>) => change(view.sort === c.name ? (view.down === !c.num ? { sort: '', down: false } : { down: !view.down }) : { sort: c.name, down: !!c.num })

  return (
    <div className="page">
      <Letterhead />
      <div className="title"><div><h1>{title}</h1>{intro && <p className="muted">{intro}</p>}</div><span className="space" />{action}
        <button className="quiet" onClick={() => printPage(`Golden Hour - ${title}`)}><Icon name="print" />Print list</button></div>

      <div className="tools" role="search">
        <div className="toolrow">
          <label className="find"><Icon name="search" /><input type="search" aria-label={`Search ${title}`} placeholder="Search by any word, name or number" value={view.words} onChange={(e) => change({ words: e.target.value })} /></label>
          <button className="quiet morefilters" aria-expanded={more} onClick={() => setMore(!more)}><Icon name="filter" />Filters{active.length > 0 && ` (${active.length})`}</button>
        </div>
        {tabs && (
          <div className="tabs" role="group" aria-label="Quick views">
            {tabs.map(([name, t]) => <button key={name} aria-pressed={view.tab === name} onClick={() => change({ tab: name })}>{name} <b>{rest?.filter(t).length ?? ''}</b></button>)}
          </div>
        )}
        <div className={more ? 'filters open' : 'filters'}>
          {choices.map(([name, of]) => {
            const counts = new Map<string, number>()
            rows?.forEach((r) => list(of(r)).forEach((v) => counts.set(v, (counts.get(v) ?? 0) + 1)))
            const picked = view.picks[name] ?? ''
            if (picked && !counts.has(picked)) counts.set(picked, 0)
            return (
              <label key={name}>{name}
                <select value={picked} className={picked ? 'on' : ''} onChange={(e) => change({ picks: { ...view.picks, [name]: e.target.value } })}>
                  <option value="">Any</option>{[...counts].sort(([a], [b]) => a.localeCompare(b)).map(([v, n]) => <option key={v} value={v}>{v} ({n})</option>)}
                </select>
              </label>
            )
          })}
          {when && <><label>From<input type="date" value={view.from} max={view.to || undefined} onChange={(e) => change({ from: e.target.value })} /></label>
            <label>Until<input type="date" value={view.to} min={view.from || undefined} onChange={(e) => change({ to: e.target.value })} /></label></>}
          {amount && <><label>{amount[0]}, at least<input type="number" min="0" step="1000" inputMode="numeric" placeholder="Tk" value={view.min} onChange={(e) => change({ min: e.target.value })} /></label>
            <label>At most<input type="number" min="0" step="1000" inputMode="numeric" placeholder="Tk" value={view.max} onChange={(e) => change({ max: e.target.value })} /></label></>}
          <label className="sorter">Sort by
            <select value={view.sort && view.sort + (view.down ? '-' : '+')} onChange={(e) => change({ sort: e.target.value.slice(0, -1), down: e.target.value.endsWith('-') })}>
              <option value="">Most useful first</option>
              {columns.filter((c) => c.by).flatMap((c) => [<option key={c.name + '+'} value={c.name + '+'}>{c.name}, rising</option>, <option key={c.name + '-'} value={c.name + '-'}>{c.name}, falling</option>])}
            </select>
          </label>
        </div>
        {rows && (
          <div className="active" aria-live="polite">
            <span>{narrowed ? `${found?.length} of ${rows.length}` : `${rows.length} in total`}</span>
            {active.map(([name, off]) => <button key={name} className="chip" onClick={() => change(off)} aria-label={`Remove filter ${name}`}>{name}<Icon name="close" /></button>)}
            {narrowed && <button className="link" onClick={() => change(fresh)}>Clear all</button>}
          </div>
        )}
      </div>

      <State error={error} loading={!rows && !error} />
      {graphs && !!found?.length && (
        <details className="graphs" open={wide}><summary>Graphs</summary><div>{graphs(found, rows!)}</div></details>
      )}
      {found?.length === 0 && <p className="empty">{narrowed ? 'Nothing fits this search and these filters.' : empty}</p>}
      {!!found?.length && (
        <div className="scroll"><table className="rows">
          <thead><tr>{columns.map((c) => (
            <th key={c.name} className={c.num ? 'n' : ''} aria-sort={view.sort === c.name ? (view.down ? 'descending' : 'ascending') : undefined}>
              {c.by ? <button onClick={() => sortBy(c)}>{c.name}</button> : c.name}
            </th>
          ))}<th><span className="hide">Open</span></th></tr></thead>
          <tbody>{found.slice(0, limit).map((r) => {
            const key = keys.get(r)!
            return (
              <tr key={key} onClick={(e) => { if (!(e.target as Element).closest('button, a') && !getSelection()?.toString()) setOpened(key) }}>
                {columns.map((c) => <td key={c.name} data-label={c.name} className={c.num ? 'n' : ''}>{c.cell(r)}</td>)}
                <td className="go"><button className="plain" aria-label={`Open the summary of ${text(r).slice(0, 60)}`} onClick={() => setOpened(key)}><Icon name="next" /></button></td>
              </tr>
            )
          })}</tbody>
        </table></div>
      )}
      {found && found.length > limit && <p className="center"><button className="quiet" onClick={() => setLimit(limit + PAGE)}>Show {Math.min(PAGE, found.length - limit)} more</button></p>}
      {row && open(row, () => setOpened(''))}
    </div>
  )
}
