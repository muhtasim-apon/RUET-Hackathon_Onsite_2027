import { useState, type FormEvent } from 'react'
import { api, useLive, type Doc, type Notice } from './api'
import { State } from './Cases'
import { bankName, date } from './words'

export function Notices() {
  const { data, error, reload } = useLive<Notice[]>('/notices', 15)
  const [editing, setEditing] = useState<Notice | null>(null)
  const [problem, setProblem] = useState('')
  const [saved, setSaved] = useState('')

  async function change(work: Promise<unknown>, message: string) {
    setProblem('')
    setSaved('')
    try { await work; setSaved(message); setEditing(null); await reload(); return true } catch (e) { setProblem((e as Error).message); return false }
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const body = Object.fromEntries(new FormData(form))
    const done = await change(editing ? api('/notices/' + editing.id, 'PUT', body) : api('/notices', 'POST', body),
      editing ? 'Replaced. The next answer uses the new text.' : 'Published. The next answer uses it.')
    if (done) form.reset()
  }
  return (
    <>
      <div className="title"><h1>Notices</h1></div>
      <p className="muted">Customers' questions are answered from your bank's documents and these notices. A change works from the next answer on.</p>
      <form className="panel wide" onSubmit={submit} key={editing?.id ?? 'new'}>
        <h2>{editing ? 'Replace a notice' : 'Add a notice'}</h2>
        <label>Title <input name="title" required maxLength={300} defaultValue={editing?.title} /></label>
        <label>Text <textarea name="body" required rows={4} defaultValue={editing?.body} /></label>
        <div><button>{editing ? 'Replace' : 'Publish'}</button> {editing && <button type="button" className="quiet" onClick={() => setEditing(null)}>Cancel</button>}</div>
        {problem && <p className="error" role="alert">{problem}</p>}
        {saved && <p role="status">{saved}</p>}
      </form>
      <State error={error} loading={!data} />
      {data?.length === 0 && <p className="empty">Your bank has no notices.</p>}
      {data?.map((n) => (
        <div className="said" key={n.id}>
          <h3>{n.title} <span className="muted">{date(n.updated_at)}</span></h3>
          <p>{n.body}</p>
          <button className="link" onClick={() => { setEditing(n); scrollTo(0, 0) }}>Replace</button>{' '}
          <button className="link" onClick={() => change(api('/notices/' + n.id, 'DELETE'), 'Removed. The next answer no longer uses it.')}>Remove</button>
        </div>
      ))}
    </>
  )
}

export function Documents() {
  const { data, error } = useLive<Doc[]>('/documents', 60)
  const [words, setWords] = useState('')
  const found = data?.filter((d) => (d.id + d.title + d.text).toLowerCase().includes(words.toLowerCase()))
  return (
    <>
      <div className="title">
        <h1>Bank documents</h1>
        <div className="filters"><label>Search <input value={words} onChange={(e) => setWords(e.target.value)} type="search" /></label></div>
      </div>
      <State error={error} loading={!data} />
      {found?.length === 0 && <p className="empty">No document has these words.</p>}
      {found?.map((d) => (
        <details className="doc" key={d.id}>
          <summary><strong>{d.id}</strong> {d.title} <span className="muted">{bankName(d.issuer)}, in force from {d.effective}{d.replaces && `, replaces ${d.replaces}`}</span></summary>
          <pre>{d.text || 'This document is a PDF without text.'}</pre>
        </details>
      ))}
    </>
  )
}
