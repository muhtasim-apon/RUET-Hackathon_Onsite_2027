import { useState } from 'react'
import { api, useLive, type Account, type CaseDetail, type CaseRow, type Decision, type Edge, type Freeze, type Message, type User } from './api'
import { Columns, Ring, sums } from './Graphs'
import { List, type Column } from './List'
import { Facts, Icon, Letterhead, MoneyBar, notify, Popup, printPage, State } from './ui'
import { bankName, date, say, taka, time, usd } from './words'

export function status(c: CaseRow) {
  if (c.outcome) return say(c.outcome)
  return c.state === 'CLOSED' ? 'Run ended first' : say(c.state)
}

export function tone(c: CaseRow) {
  if (c.state !== 'CLOSED') return 'open'
  if (c.outcome === 'RECOVERED' || c.outcome === 'RELEASED') return 'good'
  return c.outcome === 'LOST' ? 'bad' : c.outcome === 'PARTIAL' ? 'warn' : 'calm'
}

/** A second report of the same theft does not count again. */
export const isTheft = (c: CaseRow) => c.loss > 0 && c.outcome !== 'REJECTED' && c.outcome !== 'DUPLICATE'
export const urgentNow = (c: CaseRow) => c.urgent && c.live
const isOpen = (c: CaseRow) => c.state !== 'CLOSED'

const Marks = ({ c, short }: { c: CaseRow; short?: boolean }) => (
  <>
    {urgentNow(c) && <span className="tag bad">{short ? 'Urgent' : 'Urgent: money can still move'}</span>}
    {c.unsure && <span className="tag warn">{short ? 'Unsure' : 'We were unsure'}</span>}
  </>
)

export const caseTabs: [string, (c: CaseRow) => boolean][] = [
  ['All', () => true], ['Needs attention', (c) => c.urgent || c.unsure], ['Urgent', urgentNow], ['Open', isOpen], ['Closed', (c) => !isOpen(c)],
]

const sizes: [string, number, number][] = [['Under 10,000 Tk', 0, 1e4], ['10,000 to 50,000', 1e4, 5e4], ['50,000 to 100,000', 5e4, 1e5], ['100,000 and more', 1e5, Infinity]]
/** How much of the stolen money is held, for small and large thefts. */
const heldBySize = (cases: CaseRow[]) => sizes.map(([name, from, to]): [string, number | null, string] => {
  const some = cases.filter((c) => isTheft(c) && c.loss >= from && c.loss < to)
  const loss = some.reduce((n, c) => n + c.loss, 0), held = some.reduce((n, c) => n + c.frozen, 0)
  return [name, loss ? (held / loss) * 100 : null, `${some.length} cases: ${taka(held)} of ${taka(loss)} held`]
})

export function CaseList({ user, cases, error }: { user: User; cases: CaseRow[] | null; error: { message: string } | null }) {
  const admin = user.role === 'ADMIN'
  const columns: Column<CaseRow>[] = [
    { name: 'Case', by: (c) => c.id, cell: (c) => <><strong>{say(c.matter) || 'New report'}</strong><small>Case {c.id}, {c.run}</small></> },
    { name: 'State', by: status, cell: (c) => <span className="marks"><span className={'tag ' + tone(c)}>{status(c)}</span><Marks c={c} short /></span> },
    { name: 'Opened', by: (c) => c.opened_at ?? '', cell: (c) => date(c.opened_at) },
    { name: 'Banks', by: (c) => c.banks.length, cell: (c) => c.banks.map(bankName).join(', ') },
    { name: 'Amount', num: true, by: (c) => c.loss, cell: (c) => (c.loss > 0 ? <>{taka(c.loss)}{isTheft(c) && <MoneyBar loss={c.loss} held={c.frozen} gone={c.cashed_out} />}</> : '') },
    { name: 'Held', num: true, by: (c) => c.frozen, cell: (c) => (isTheft(c) ? taka(c.frozen) : '') },
  ]
  if (admin) columns.push({ name: 'AI cost', num: true, by: (c) => c.cost_usd, cell: (c) => usd(c.cost_usd) })
  return (
    <List id="cases" title="Cases" rows={cases} error={error} columns={columns} tabs={caseTabs}
      intro={cases && cases.length >= 300 ? 'The newest 300 cases, the ones that need attention first.' : 'The ones that need attention come first. Select a row for its summary.'}
      empty="No cases here yet. They appear as soon as a customer reports something."
      rowKey={(c) => String(c.id)}
      text={(c) => [`Case ${c.id}`, c.city_case_id, c.run, say(c.matter), status(c), say(c.certainty), c.banks.map(bankName).join(' '), c.banks.join(' '), c.loss, c.loss.toLocaleString('en-US'), c.unsure && 'unsure', c.urgent && 'urgent'].filter(Boolean).join(' ')}
      choices={[['Bank', (c) => c.banks.map(bankName)], ['What happened', (c) => say(c.matter)], ['State', status], ['How sure', (c) => say(c.certainty)], ['Run', (c) => c.run]]}
      graphs={(shown, all) => <>
        <Ring title="What customers reported" centre={shown.length === 1 ? 'case' : 'cases'} label={String} items={sums(shown, all, (c) => say(c.matter) || 'New report')} />
        <Columns title="Stolen money held, by size of theft" top={100} label={(n) => `${Math.round(n)}%`} items={heldBySize(shown)} />
      </>}
      when={(c) => c.opened_at} amount={['Amount', (c) => c.loss]}
      open={(c, close) => <CasePopup c={c} user={user} onClose={close} />} />
  )
}

/** The short version of a case: the money, the reason, and what we were unsure about. */
export function CasePopup({ c, user, onClose }: { c: CaseRow; user: User; onClose: () => void }) {
  const { data, error } = useLive<CaseDetail>('/cases/' + c.id)
  const doubts = [...new Set(data?.decisions?.flatMap((d) => d.doubts ?? []))]
  const last = data?.decisions?.at(-1)
  return (
    <Popup title={`Case ${c.id}: ${say(c.matter) || 'New report'}`} onClose={onClose}
      note={<><span className={'tag ' + tone(c)}>{status(c)}</span><Marks c={c} /></>}
      actions={<a className="button" href={'#/case/' + c.id}>Open the full case<Icon name="next" /></a>}>
      {isTheft(c) && (
        <div className="headline">
          <p><strong>{Math.round((c.frozen / c.loss) * 100)}%</strong> of {taka(c.loss)} is held</p>
          <MoneyBar loss={c.loss} held={c.frozen} gone={c.cashed_out} legend />
        </div>
      )}
      <Facts items={[
        ['Opened', date(c.opened_at)], ['Closed', date(c.closed_at)], ['Banks', c.banks.map(bankName).join(', ')], ['How sure we are', say(c.certainty)],
        ['Amount reported', !isTheft(c) && c.loss > 0 ? taka(c.loss) : ''], ['Run', c.run], ['Number in the city', c.city_case_id], ['AI cost', user.role === 'ADMIN' ? usd(c.cost_usd) : ''],
      ]} />
      <State error={error} loading={!data && !error} />
      {doubts.length > 0 && <div className="unsure"><h3>What we were unsure about</h3><ul>{doubts.map((d) => <li key={d}>{d}</li>)}</ul></div>}
      {last && <><h3>Latest decision: {say(last.choice)}</h3><p className="text">{last.reason}</p></>}
      {!!data?.edges?.length && <><h3>Where the money went</h3><MoneyMap edges={data.edges} accounts={data.accounts ?? []} freezes={data.freezes ?? []} /></>}
      {!!data?.freezes?.length && <><h3>Freezes</h3><Freezes freezes={data.freezes} /></>}
      {data?.messages?.[0] && <><h3>What was reported</h3><MessageCard m={data.messages[0]} /></>}
    </Popup>
  )
}

const goTo = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })

export function CasePage({ id, user }: { id: string; user: User }) {
  const { data: c, error, reload } = useLive<CaseDetail>('/cases/' + id)
  const back = <p className="back"><a href="#/cases"><Icon name="back" />All cases</a></p>
  if (!c) return <div className="page">{back}<State error={error} loading={!error} /></div>
  const doubts = [...new Set(c.decisions?.flatMap((d) => d.doubts ?? []))]
  const theft = isTheft(c)
  const money = !!c.edges?.length
  return (
    <article className="page">
      <Letterhead />
      {back}
      <div className="casehead">
        <div className="title">
          <div><h1>{say(c.matter) || 'New report'}</h1>
            <p>Case {c.id} in run {c.run}{c.city_case_id && ` (${c.city_case_id} in the city)`}. Opened {date(c.opened_at)}{c.closed_at && `, closed ${time(c.closed_at)}`}.</p></div>
          <span className="space" />
          <button className="light" onClick={() => printPage(`Golden Hour - Case ${c.id}`)}><Icon name="print" />Print case</button>
        </div>
        <p className="marks"><span className={'tag ' + tone(c)}>{status(c)}</span><Marks c={c} /></p>
      </div>
      <State error={error} />
      <div className="card">
        {theft && <MoneyBar loss={c.loss} held={c.frozen} gone={c.cashed_out} legend />}
        <Facts items={[
          [theft ? 'Stolen' : 'Amount reported', c.loss > 0 ? taka(c.loss) : ''], ['Held', theft ? `${taka(c.frozen)} (${Math.round((c.frozen / c.loss) * 100)}%)` : ''],
          ['How sure we are', say(c.certainty)], ['Banks', c.banks.map(bankName).join(', ')], ['AI cost', user.role === 'ADMIN' ? usd(c.cost_usd) : ''],
        ]} />
      </div>

      <nav className="jump" aria-label="Parts of this case">
        {money && <button onClick={() => goTo('money')}>Money</button>}
        <button onClick={() => goTo('decisions')}>Decisions <b>{c.decisions?.length ?? 0}</b></button>
        <button onClick={() => goTo('messages')}>Messages <b>{c.messages?.length ?? 0}</b></button>
        <button onClick={() => goTo('steps')}>Step by step <b>{c.steps?.length ?? 0}</b></button>
      </nav>

      {(doubts.length > 0 || c.unsure) && (
        <section className="unsure">
          <h2>What we were unsure about</h2>
          {doubts.length > 0 ? <ul>{doubts.map((d) => <li key={d}>{d}</li>)}</ul> : <p>The first message did not say enough, or a bank refused a request. The timeline shows how it was settled.</p>}
        </section>
      )}

      {money && (
        <section id="money" className="card">
          <h2>Where the money went</h2>
          <MoneyMap edges={c.edges!} accounts={c.accounts ?? []} freezes={c.freezes ?? []} />
          <details>
            <summary>The same as a table</summary>
            <div className="scroll"><table>
              <thead><tr><th>Time</th><th>From</th><th>To</th><th className="n">Stolen part</th><th>Payment</th></tr></thead>
              <tbody>{c.edges!.map((e) => <tr key={e.ref}><td>{time(e.at)}</td><td>{bankName(e.from_bank)} {e.from}</td><td>{e.to_bank === 'CASH' ? 'Cash' : `${bankName(e.to_bank)} ${e.to}`}</td><td className="n">{taka(e.stolen)}</td><td>{e.ref}</td></tr>)}</tbody>
            </table></div>
          </details>
          {!!c.freezes?.length && <><h3>Freezes</h3><Freezes freezes={c.freezes} /></>}
        </section>
      )}

      {!!c.links?.length && (
        <section className="card">
          <h2>Linked cases</h2>
          <ul>{c.links.map((l) => <li key={l.case_id + l.account_id}><a href={'#/case/' + l.case_id}>Case {l.case_id}</a>: {l.reason} ({l.account_id})</li>)}</ul>
        </section>
      )}

      <section id="decisions">
        <h2>Decisions and reasons</h2>
        {c.decisions?.map((d) => <DecisionCard key={d.id} d={d} canCorrect={user.role === 'OFFICER'} onSaved={reload} />) ?? <p className="empty">No decision yet.</p>}
      </section>

      <section id="messages">
        <h2>What was said</h2>
        {c.messages?.map((m) => <MessageCard key={m.message_id} m={m} />)}
        {c.to_caller && <div className="said ours"><h3>Our explanation to the caller</h3><p>{c.to_caller}</p></div>}
        {c.to_bank && <div className="said ours"><h3>Our report to the bank</h3><p>{c.to_bank}</p></div>}
      </section>

      <section id="steps" className="card">
        <h2>Step by step</h2>
        <ol className="timeline">
          {c.steps?.map((s, i) => <li key={i}><time>{time(s.at)}</time><div><strong>{s.summary}</strong>{s.result && <p>{s.result}</p>}</div></li>)}
        </ol>
      </section>
    </article>
  )
}

const Freezes = ({ freezes }: { freezes: Freeze[] }) => (
  <div className="scroll"><table>
    <thead><tr><th>Freeze</th><th>Bank</th><th>Account</th><th className="n">Amount</th><th>State</th><th>Allowed by</th></tr></thead>
    <tbody>{freezes.map((f) => <tr key={f.freeze_id}><td>{f.freeze_id}</td><td>{bankName(f.bank)}</td><td>{f.account_id}</td><td className="n">{taka(f.amount)}</td>
      <td>{say(f.status)}, {say(f.kind)}{f.kind === 'TEMPORARY' && f.status === 'ACTIVE' && f.ends_at && ` until ${time(f.ends_at)}`}</td><td>{f.basis}</td></tr>)}</tbody>
  </table></div>
)

function DecisionCard({ d, canCorrect, onSaved }: { d: Decision; canCorrect: boolean; onSaved: () => void }) {
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState('')
  const [error, setError] = useState('')
  const save = () => api(`/decisions/${d.id}/correction`, 'POST', { reason }).then(() => { setOpen(false); setReason(''); notify('Saved. The next similar case uses your correction and shows it.'); onSaved() }, (e) => setError(e.message))
  return (
    <div className="decision">
      <h3><time>{time(d.at)}</time> {say(d.choice)} <span className="muted">{say(d.certainty)}</span></h3>
      <p>{d.reason}</p>
      {!!d.signals_for?.length && <><h4>Signs of fraud</h4><ul>{d.signals_for.map((s) => <li key={s}>{s}</li>)}</ul></>}
      {!!d.signals_against?.length && <><h4>Signs against it</h4><ul>{d.signals_against.map((s) => <li key={s}>{s}</li>)}</ul></>}
      <p className="muted small">
        {!!d.evidence?.length && <>Evidence: {d.evidence.join(', ')}. </>}
        {!!d.documents?.length && <>Document: {d.documents.join(', ')}. </>}
        {d.rejected_alternative && <>We did not choose: {d.rejected_alternative}.</>}
      </p>
      {d.correction && <p className="correction"><strong>An officer says this was wrong:</strong> {d.correction}</p>}
      {canCorrect && !open && <button className="link" onClick={() => setOpen(true)}>This decision is wrong</button>}
      {open && (
        <div className="correct">
          <p className="muted small">{d.choice === 'FREEZE' || d.choice === 'CONFIRM' ? 'This says that the account is honest. We then need stronger signs to freeze it again.'
            : d.choice === 'REJECTED' ? 'This says that we should have acted. The next report about the same account starts as suspected.'
            : 'Later cases like this one show what you write.'} Only your bank and Golden Hour can read your reason.</p>
          <label>Why is it wrong? <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={2} /></label>
          {error && <p className="error" role="alert">{error}</p>}
          <button onClick={save}>Save correction</button> <button className="quiet" onClick={() => setOpen(false)}>Cancel</button>
        </div>
      )}
    </div>
  )
}

function MessageCard({ m }: { m: Message }) {
  return (
    <div className="said">
      <h3>{m.customer} <span className="muted">{bankName(m.bank)}, {date(m.at)}</span></h3>
      <p>{m.body}</p>
      {m.reply && <div className="said ours"><h3>Our answer</h3><p>{m.reply}</p></div>}
    </div>
  )
}

export function Replies({ user }: { user: User }) {
  const { data, error } = useLive<Message[]>('/replies', 5)
  return (
    <List id="replies" title="Answers" intro="Messages that were answered without opening a case." rows={data} error={error}
      empty="No questions have been answered yet." rowKey={(m) => m.run + m.message_id + m.at}
      text={(m) => [m.customer, bankName(m.bank), m.body, m.reply, m.route_reason, m.run].filter(Boolean).join(' ')}
      columns={[
        { name: 'Customer', by: (m) => m.customer, cell: (m) => <><strong>{m.customer}</strong><small>{bankName(m.bank)}</small></> },
        { name: 'Message', cell: (m) => <span className="clip">{m.body}</span> },
        { name: 'Our answer', cell: (m) => <span className="clip">{m.reply ?? 'No answer yet'}</span> },
        { name: 'Received', by: (m) => m.at ?? '', cell: (m) => date(m.at) },
        { name: 'Run', by: (m) => m.run, cell: (m) => m.run },
      ]}
      choices={[...(user.role === 'ADMIN' ? [['Bank', (m: Message) => bankName(m.bank)] as [string, (m: Message) => string]] : []), ['Run', (m) => m.run], ['Answer', (m) => (m.reply ? 'Sent' : 'Not yet')]]}
      when={(m) => m.at}
      open={(m, close) => (
        <Popup title={`Message from ${m.customer}`} onClose={close}>
          <Facts items={[['Bank', bankName(m.bank)], ['Received', date(m.at)], ['Run', m.run], ['Why no case', m.route_reason]]} />
          <MessageCard m={m} />
        </Popup>
      )} />
  )
}

/** One column for each step of the trail. Each box says its state in words, not by colour alone. */
function MoneyMap({ edges, accounts, freezes }: { edges: Edge[]; accounts: Account[]; freezes: Freeze[] }) {
  const W = 190, H = 84, GAP_X = 120, GAP_Y = 18
  type Box = { key: string; name: string; bank: string; col: number; text: string; kind: string }
  const boxes = new Map<string, Box>()
  const held = (id: string) => freezes.filter((f) => f.account_id === id && f.status !== 'LAPSED' && f.status !== 'RELEASED').reduce((n, f) => n + f.amount, 0)
  for (const e of edges) if (e.depth === 0) boxes.set(e.from, { key: e.from, name: e.from, bank: e.from_bank, col: 0, text: "Victim's account", kind: 'start' })
  for (const a of accounts) {
    if (boxes.has(a.account_id)) continue
    const frozen = held(a.account_id)
    const [text, kind] = frozen ? [`Frozen: ${taka(frozen)}`, 'held']
      : !a.involved ? ['Looks honest, not frozen', 'honest']
      : a.remaining > 99 ? [`Still there: ${taka(a.remaining)}`, 'moving'] : ['All moved on', 'passed']
    boxes.set(a.account_id, { key: a.account_id, name: a.account_id, bank: a.bank, col: a.depth + 1, text, kind })
  }
  const target = (e: Edge) => (e.to_bank === 'CASH' ? 'cash:' + e.from : e.to || 'hidden:' + e.ref)
  for (const e of edges) {
    const key = target(e)
    const col = (boxes.get(e.from)?.col ?? 0) + 1
    if (e.to_bank === 'CASH') {
      const sum = edges.filter((x) => x.from === e.from && x.to_bank === 'CASH').reduce((n, x) => n + x.stolen, 0)
      boxes.set(key, { key, name: 'Cash', bank: 'CASH', col, text: `Taken out: ${taka(sum)}`, kind: 'gone' })
    } else if (!boxes.has(key)) boxes.set(key, { key, name: 'Unknown account', bank: e.to_bank, col, text: 'The bank does not show it', kind: 'passed' })
  }
  const columns: Box[][] = []
  for (const b of boxes.values()) (columns[b.col] ??= []).push(b)
  const place = new Map<string, { x: number; y: number }>()
  const rows = Math.max(...columns.map((c) => c?.length ?? 0))
  const height = rows * (H + GAP_Y) + 10
  columns.forEach((column, x) => column?.forEach((b, i) => {
    const top = (height - column.length * (H + GAP_Y) + GAP_Y) / 2
    place.set(b.key, { x: x * (W + GAP_X) + 2, y: top + i * (H + GAP_Y) })
  }))
  const width = columns.length * (W + GAP_X) - GAP_X + 4
  return (
      <div className="map" tabIndex={0} role="group" aria-label="Money map, scrolls sideways">
        <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Map of the stolen money. The list below gives the same facts.">
          <defs><marker id="tip" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0l8 4-8 4z" /></marker></defs>
          {edges.map((e) => {
            const a = place.get(e.from), b = place.get(target(e))
            if (!a || !b) return null
            const back = b.x <= a.x
            const x1 = back ? a.x : a.x + W, y1 = a.y + H / 2, x2 = back ? b.x + W : b.x - 2, y2 = b.y + H / 2
            const mid = (x1 + x2) / 2
            return (
              <g key={e.ref} className="arrow">
                <path d={`M${x1} ${y1}C${mid} ${y1} ${mid} ${y2} ${x2} ${y2}`} markerEnd="url(#tip)" />
                <text x={mid} y={(y1 + y2) / 2 - 6} textAnchor="middle">{e.stolen.toLocaleString('en-US')}</text>
                <text x={mid} y={(y1 + y2) / 2 + 14} textAnchor="middle" className="muted">{time(e.at)}</text>
                <title>{`${e.ref}: ${taka(e.stolen)} at ${time(e.at)}`}</title>
              </g>
            )
          })}
          {[...boxes.values()].map((b) => {
            const p = place.get(b.key)!
            return (
              <g key={b.key} transform={`translate(${p.x} ${p.y})`} className={'box ' + b.kind}>
                <rect width={W} height={H} rx="10" /><rect width="6" height={H} rx="3" className="edge" />
                <text x="18" y="25" className="muted">{bankName(b.bank)}</text>
                <text x="18" y="46" className="name">{b.name}</text>
                <text x="18" y="68">{b.text}</text>
              </g>
            )
          })}
        </svg>
      </div>
  )
}
