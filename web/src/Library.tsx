import { useState, type FormEvent } from 'react'
import { api, useLive, type Doc, type Notice } from './api'
import { List } from './List'
import { Facts, Icon, notify, Popup } from './ui'
import { bankName, date } from './words'

export function Notices() {
  const { data, error, reload } = useLive<Notice[]>('/notices', 15)
  const [editing, setEditing] = useState<Notice | 'new' | null>(null)
  const [problem, setProblem] = useState('')
  const old = editing === 'new' ? null : editing

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const body = Object.fromEntries(new FormData(event.currentTarget))
    setProblem('')
    try {
      await (old ? api('/notices/' + old.id, 'PUT', body) : api('/notices', 'POST', body))
      notify(old ? 'Replaced. The next answer uses the new text.' : 'Published. The next answer uses it.')
      setEditing(null)
      await reload()
    } catch (e) { setProblem((e as Error).message) }
  }
  const remove = (n: Notice, close: () => void) => api('/notices/' + n.id, 'DELETE')
    .then(() => { notify('Removed. The next answer no longer uses it.'); close(); reload() }, (e) => notify(e.message, true))
  return (
    <>
      <List id="notices" title="Notices" intro="Customers' questions are answered from your bank's documents and these notices. A change works from the next answer on."
        action={<button onClick={() => { setProblem(''); setEditing('new') }}><Icon name="plus" />Add a notice</button>}
        rows={data} error={error} empty="Your bank has no notices." rowKey={(n) => String(n.id)} text={(n) => `${n.title} ${n.body}`}
        columns={[
          { name: 'Title', by: (n) => n.title, cell: (n) => <strong>{n.title}</strong> },
          { name: 'Text', cell: (n) => <span className="clip">{n.body}</span> },
          { name: 'Changed', by: (n) => n.updated_at, cell: (n) => date(n.updated_at) },
        ]}
        when={(n) => n.updated_at}
        open={(n, close) => (
          <Popup title={n.title} note={`Changed ${date(n.updated_at)}`} onClose={close}
            actions={<><button className="danger" onClick={() => remove(n, close)}>Remove</button><button onClick={() => { close(); setProblem(''); setEditing(n) }}>Replace</button></>}>
            <p className="text">{n.body}</p>
          </Popup>
        )} />
      {editing && (
        <Popup title={old ? 'Replace a notice' : 'Add a notice'} onClose={() => setEditing(null)} actions={<button form="notice">{old ? 'Replace' : 'Publish'}</button>}>
          <form id="notice" className="form" onSubmit={save}>
            <label>Title <input name="title" required maxLength={300} defaultValue={old?.title} /></label>
            <label>Text <textarea name="body" required rows={7} defaultValue={old?.body} /></label>
            {problem && <p className="error" role="alert">{problem}</p>}
          </form>
        </Popup>
      )}
    </>
  )
}

export function Documents() {
  const { data, error } = useLive<Doc[]>('/documents', 60)
  const replaced = new Set(data?.map((d) => d.replaces))
  const standing = (d: Doc) => (replaced.has(d.id) ? 'Has a replacement' : 'Newest version')
  return (
    <List id="documents" title="Bank documents" intro="The rules our decisions rest on. The search also looks inside the text." rows={data} error={error} empty="There are no documents."
      rowKey={(d) => d.id} text={(d) => `${d.id} ${d.title} ${bankName(d.issuer)} ${d.text}`}
      columns={[
        { name: 'Document', by: (d) => d.title, cell: (d) => <><strong>{d.title}</strong><small>{d.id}</small></> },
        { name: 'Issued by', by: (d) => bankName(d.issuer), cell: (d) => bankName(d.issuer) },
        { name: 'In force from', by: (d) => d.effective, cell: (d) => d.effective },
        { name: 'Version', by: standing, cell: (d) => <span className={'tag ' + (replaced.has(d.id) ? 'calm' : 'good')}>{standing(d)}</span> },
      ]}
      choices={[['Issued by', (d) => bankName(d.issuer)], ['Version', standing], ['Text', (d) => (d.text ? 'Readable here' : 'PDF without text')]]} when={(d) => d.effective}
      open={(d, close) => (
        <Popup title={d.title} note={<span className={'tag ' + (replaced.has(d.id) ? 'calm' : 'good')}>{standing(d)}</span>} onClose={close}>
          <Facts items={[['Number', d.id], ['Issued by', bankName(d.issuer)], ['In force from', d.effective], ['Replaces', d.replaces]]} />
          <p className="text">{d.text || 'This document is a PDF without text.'}</p>
        </Popup>
      )} />
  )
}
