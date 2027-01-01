import type { ReactNode } from 'react'

// Graphs above a list. They are drawn from the rows that are shown, so they follow new data and every filter.

/** Adds up a number for each name, in the order of `all`, so a name keeps its place and colour when rows are filtered. */
export function sums<T>(shown: T[], all: T[], name: (row: T) => string, of: (row: T) => number = () => 1) {
  const add = (rows: T[]) => { const m = new Map<string, number>(); rows.forEach((r) => m.set(name(r), (m.get(name(r)) ?? 0) + of(r))); return m }
  const now = add(shown)
  return [...add(all)].sort((a, b) => b[1] - a[1]).map(([n]): [string, number] => [n, now.get(n) ?? 0])
}

const Graph = ({ title, children }: { title: string; children: ReactNode }) => <section className="card graph"><h2>{title}</h2>{children}</section>

/** Upright bars. A value of null means there is nothing to measure. */
export function Columns({ title, items, label, top }: { title: string; items: [string, number | null, string?][]; label: (n: number) => string; top?: number }) {
  const most = top ?? Math.max(...items.map(([, n]) => n ?? 0))
  return (
    <Graph title={title}>
      {!items.length ? <p className="empty">Nothing to measure yet.</p> : <ol className="upright">{items.map(([name, n, note], i) => (
        <li key={i} title={note ?? name}>
          <span className="plot"><b>{n === null ? 'None' : label(n)}</b><i style={{ height: `${most && n ? Math.min(n / most, 1) * 82 : 0}%` }} /></span><small>{name}</small>
        </li>
      ))}</ol>}
    </Graph>
  )
}

/** A ring of shares. From the sixth name on they are put together. */
export function Ring({ title, items, label, centre }: { title: string; items: [string, number][]; label: (n: number) => string; centre: string }) {
  const parts: [string, number][] = items.length > 5 ? [...items.slice(0, 4), ['Other', items.slice(4).reduce((n, [, k]) => n + k, 0)]] : items
  const all = parts.reduce((n, [, k]) => n + k, 0)
  const share = (n: number) => (all ? (n / all) * 100 : 0)
  const gap = parts.filter(([, n]) => n > 0).length > 1 ? 1 : 0
  let from = 0
  return (
    <Graph title={title}>
      <div className="ring">
        <svg viewBox="0 0 120 120" aria-hidden="true">
          {parts.map(([name, n], i) => {
            const start = from
            from += share(n)
            return <circle key={name} className={'r' + i} cx="60" cy="60" r="47" pathLength="100" strokeDasharray={`${Math.max(share(n) - gap, 0)} 100`} strokeDashoffset={-start} />
          })}
          <text x="60" y="61">{label(all)}</text><text className="of" x="60" y="76">{centre}</text>
        </svg>
        <ul>{parts.map(([name, n], i) => n > 0 && <li key={name}><i className={'r' + i} /><span>{name}</span><b>{label(n)}</b><small>{Math.round(share(n))}%</small></li>)}</ul>
      </div>
    </Graph>
  )
}
