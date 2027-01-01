import { useEffect, useRef, useState, type ReactNode } from 'react'
import { taka } from './words'

const paths = {
  home: 'M3 10.5 12 3l9 7.5M5.5 9v11h13V9M10 20v-6h4v6',
  cases: 'M4 7h16v13H4zM9 7V4h6v3M4 12h16',
  answers: 'M4 5h16v11H9l-5 4zM8 9h8M8 12h5',
  banks: 'M3 9l9-5 9 5zM5 9v9M10 9v9M14 9v9M19 9v9M3 20h18',
  people: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20c0-4 3-6 6.500-6s6.500 2 6.500 6M16 4.500a3.500 3.500 0 0 1 0 6.200M18 14.500c2.200.800 3.500 2.700 3.500 5.500',
  runs: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3.500 2',
  cost: 'M4 20V10M10 20V4M16 20v-7M21 20H3',
  failures: 'M12 4 2.500 20h19zM12 10v4.500M12 17.200v.1',
  documents: 'M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6',
  notices: 'M4 10v4h3l8 5V5L7 10zM18.500 9a4 4 0 0 1 0 6',
  search: 'M10.500 17a6.500 6.500 0 1 0 0-13 6.500 6.500 0 0 0 0 13zM15.500 15.500 21 21',
  filter: 'M3 5h18l-7 8.500V20l-4-2v-4.500z',
  print: 'M7 8V3h10v5M7 17H4V8h16v9h-3M7 14h10v7H7z',
  close: 'M5 5l14 14M19 5 5 19',
  menu: 'M3 6h18M3 12h18M3 18h18',
  side: 'M3 4h18v16H3zM9 4v16M16 9l-3 3 3 3',
  next: 'M9 5l7 7-7 7',
  back: 'M15 5l-7 7 7 7',
  out: 'M10 4H4v16h6M15 8l4 4-4 4M19 12H9',
  lock: 'M5 11h14v9H5zM8 11V8a4 4 0 0 1 8 0v3',
  plus: 'M12 5v14M5 12h14',
  mail: 'M3 6h18v12H3zM3 7l9 6.500L21 7',
  eye: 'M2 12s3.600-6.500 10-6.500S22 12 22 12s-3.600 6.500-10 6.500S2 12 2 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',
  hidden: 'M2 12s3.600-6.500 10-6.500S22 12 22 12s-3.600 6.500-10 6.500S2 12 2 12zM4 20 20 4',
}
export type IconName = keyof typeof paths
export const Icon = ({ name }: { name: IconName }) => <svg className="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={paths[name]} /></svg>

/** A neutral picture for a person. The service stores no photos. */
export const Avatar = ({ large }: { large?: boolean }) => (
  <span className={large ? 'avatar large' : 'avatar'} aria-hidden="true">
    <svg viewBox="0 0 40 40"><circle cx="20" cy="15.500" r="6.800" /><path d="M6.500 37c0-8.500 6-13 13.500-13s13.500 4.500 13.500 13z" /></svg>
  </span>
)

export function State({ error, loading }: { error?: { message: string } | null; loading?: boolean }) {
  if (error) return <p className="error" role="alert">{error.message}</p>
  return loading ? <div className="skeleton" role="status" aria-label="Loading"><i /><i /><i /><i /></div> : null
}

/** How much of the stolen money is held, still moving, or taken out as cash. */
export function MoneyBar({ loss, held, gone, legend }: { loss: number; held: number; gone?: number; legend?: boolean }) {
  const rest = Math.max(loss - held - (gone ?? 0), 0)
  const parts: [string, number, string][] = gone === undefined ? [['held', held, 'Held'], ['rest', rest, 'Not held']]
    : [['held', held, 'Held'], ['moving', rest, 'Not held'], ['gone', gone, 'Taken out as cash']]
  const shown = parts.filter(([, n]) => n > 0)
  const label = shown.map(([, n, word]) => `${word}: ${taka(n)} (${Math.round((n / loss) * 100)}%)`).join(', ')
  return (
    <>
      <span className={legend ? 'moneybar tall' : 'moneybar'} role="img" aria-label={label} title={label}>
        {shown.map(([name, n]) => <i key={name} className={name} style={{ flexGrow: n }} />)}
      </span>
      {legend && <span className="key">{parts.map(([name, n, word]) => <span key={name}><i className={name} />{word} <b>{taka(n)}</b></span>)}</span>}
    </>
  )
}

/** Opens the print window. The title becomes the name of a saved PDF. */
export function printPage(title: string) {
  const before = document.title
  document.title = title
  window.print()
  document.title = before
}

/** Only on paper: whose document this is, and when it was printed. */
export const Letterhead = () => (
  <div className="letterhead"><strong>Golden Hour</strong><span>Printed {new Date().toLocaleString('en-GB', { timeZone: 'Asia/Dhaka', dateStyle: 'medium', timeStyle: 'short' })}, Dhaka time</span></div>
)

/** A pop-up over the page. Escape, the cross and a click beside it close it. Cancelling a file chooser inside it does not. */
export function Popup({ title, note, onClose, actions, children }: { title: string; note?: ReactNode; onClose: () => void; actions?: ReactNode; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [leaving, setLeaving] = useState(false)
  useEffect(() => { dialog.current?.showModal() }, [])
  function leave() {
    setLeaving(true)
    // closing it first gives the focus back to the row it came from
    setTimeout(() => { dialog.current?.close(); onClose() }, matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 170)
  }
  return (
    <dialog ref={dialog} className={leaving ? 'popup leaving' : 'popup'} aria-label={title}
      onCancel={(e) => { if (e.target === e.currentTarget) { e.preventDefault(); leave() } }} onMouseDown={(e) => { if (e.target === e.currentTarget) leave() }}>
      <div className="sheet">
        <Letterhead />
        <header>
          <div><h2>{title}</h2>{note && <div className="note">{note}</div>}</div>
          <button className="plain" onClick={leave} aria-label="Close"><Icon name="close" /></button>
        </header>
        <div className="body">{children}</div>
        <footer>
          <button className="quiet" onClick={() => printPage(`Golden Hour - ${title}`)}><Icon name="print" />Print</button>
          <span className="space" />
          {actions}
        </footer>
      </div>
    </dialog>
  )
}

/** Small facts side by side. Empty ones are left out. */
export const Facts = ({ items }: { items: [string, ReactNode][] }) => (
  <dl className="facts">{items.filter(([, v]) => v !== '' && v != null).map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
)

/** Tells the reader in a corner of the page that something worked, or did not. */
export const notify = (text: string, bad = false) => dispatchEvent(new CustomEvent('notify', { detail: { text, bad } }))
export function Toast() {
  const [note, setNote] = useState<{ text: string; bad: boolean } | null>(null)
  useEffect(() => {
    let timer = 0
    const show = (e: Event) => { setNote((e as CustomEvent).detail); clearTimeout(timer); timer = window.setTimeout(() => setNote(null), 5000) }
    addEventListener('notify', show)
    return () => { removeEventListener('notify', show); clearTimeout(timer) }
  }, [])
  return <div className="toast" role="status">{note && <p key={note.text} className={note.bad ? 'bad' : ''}>{note.text}</p>}</div>
}
