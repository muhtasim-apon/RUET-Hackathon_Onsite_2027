import { useState } from 'react'
import { api, useLive, type Account, type CaseDetail, type CaseRow, type Decision, type Edge, type Freeze, type Message, type User } from './api'
import { bankName, date, say, taka, time, usd } from './words'

export function State({ error, loading }: { error?: { message: string } | null; loading?: boolean }) {
  if (error) return <p className="error" role="alert">{error.message}</p>
  return loading ? <p className="muted">Loading...</p> : null
}

function status(c: CaseRow) {
  if (c.outcome) return say(c.outcome)
  return c.state === 'CLOSED' ? 'Run ended first' : say(c.state)
}

function tone(c: CaseRow) {
  if (c.state !== 'CLOSED') return 'open'
  if (c.outcome === 'RECOVERED' || c.outcome === 'RELEASED') return 'good'
  return c.outcome === 'LOST' ? 'bad' : c.outcome === 'PARTIAL' ? 'warn' : 'calm'
}

/** A thin bar: how much of the stolen money is held, taken out, or still moving. */
function MoneyBar({ c }: { c: CaseRow }) {
  if (!c.loss || c.outcome === 'REJECTED') return null
  const moving = Math.max(c.loss - c.frozen - c.cashed_out, 0)
  const parts = [['held', c.frozen, 'frozen'], ['gone', c.cashed_out, 'taken out'], ['moving', moving, 'not held yet']] as const
  const label = parts.filter(([, n]) => n > 0).map(([, n, word]) => `${taka(n)} ${word}`).join(', ')
  return (
    <div className="moneybar" role="img" aria-label={label} title={label}>
      {parts.map(([name, n]) => n > 0 && <i key={name} className={name} style={{ flexGrow: n }} />)}
    </div>
  )
}

export function CaseList({ user }: { user: User }) {
  const { data, error } = useLive<CaseRow[]>('/cases')
  const [run, setRun] = useState('')
  const [show, setShow] = useState('all')
  const runs = [...new Set(data?.map((c) => c.run))]
  const list = data?.filter((c) => (!run || c.run === run) &&
    (show === 'all' || (show === 'attention' ? c.urgent || c.unsure : show === 'open' ? c.state !== 'CLOSED' : c.state === 'CLOSED')))
  const urgent = data?.filter((c) => c.urgent && c.live).length ?? 0
  return (
    <>
      <div className="title">
        <h1>Cases</h1>
        {urgent > 0 && <span className="tag bad">{urgent} urgent now</span>}
        <div className="filters">
          <label>Show <select value={show} onChange={(e) => setShow(e.target.value)}>
            <option value="all">All cases</option><option value="attention">Needs attention</option><option value="open">Open</option><option value="closed">Closed</option>
          </select></label>
          <label>Run <select value={run} onChange={(e) => setRun(e.target.value)}>
            <option value="">All runs</option>{runs.map((r) => <option key={r}>{r}</option>)}
          </select></label>
        </div>
      </div>
      <State error={error} loading={!data} />
      {list?.length === 0 && <p className="empty">No cases here yet. They appear as soon as a customer reports something.</p>}
      <ul className="cases">
        {list?.map((c) => (
          <li key={c.id}>
            <a href={'#/case/' + c.id}>
              <span className={'tag ' + tone(c)}>{status(c)}</span>
              <span className="what">
                <strong>{say(c.matter)}</strong> <span className="muted">case {c.id}, {c.run}{c.opened_at && ', ' + date(c.opened_at)}</span>
                <span className="marks">
                  {c.urgent && c.live && <b className="tag bad">Urgent: money can still move</b>}
                  {c.unsure && <b className="tag warn">We were unsure</b>}
                </span>
              </span>
              <span className="banks">{c.banks.map(bankName).join(', ')}</span>
              <span className="sum">
                {c.loss > 0 && <><strong>{taka(c.loss)}</strong><MoneyBar c={c} /></>}
                {user.role === 'ADMIN' && <small className="muted">LLM {usd(c.cost_usd)}</small>}
              </span>
            </a>
          </li>
        ))}
      </ul>
    </>
  )
}

export function CasePage({ id, user }: { id: string; user: User }) {
  const { data: c, error, reload } = useLive<CaseDetail>('/cases/' + id)
  if (!c) return <State error={error} loading />
  const doubts = [...new Set(c.decisions?.flatMap((d) => d.doubts ?? []))]
  const isTheft = c.loss > 0 && c.outcome !== 'REJECTED'
  return (
    <article>
      <p><a href={user.role === 'ADMIN' ? '#/cases' : '#/'}>&larr; All cases</a></p>
      <div className="title">
        <h1>{say(c.matter)}</h1>
        <span className={'tag ' + tone(c)}>{status(c)}</span>
        {c.urgent && c.live && <span className="tag bad">Urgent: money can still move</span>}
      </div>
      <p className="muted">Case {c.id} in run {c.run}{c.city_case_id && ` (${c.city_case_id} in the city)`}. Opened {date(c.opened_at)}{c.closed_at && `, closed ${time(c.closed_at)}`}. Banks: {c.banks.map(bankName).join(', ')}.</p>
      <State error={error} />

      <dl className="figures">
        {c.loss > 0 && <div><dt>{isTheft ? 'Stolen' : 'Amount reported'}</dt><dd>{taka(c.loss)}</dd></div>}
        {isTheft && <div><dt>Frozen</dt><dd>{taka(c.frozen)}</dd></div>}
        {isTheft && <div><dt>Taken out as cash</dt><dd>{taka(c.cashed_out)}</dd></div>}
        <div><dt>How sure we are</dt><dd>{say(c.certainty)}</dd></div>
        {user.role === 'ADMIN' && <div><dt>LLM cost</dt><dd>{usd(c.cost_usd)}</dd></div>}
      </dl>

      {(doubts.length > 0 || c.unsure) && (
        <section className="unsure">
          <h2>What we were unsure about</h2>
          {doubts.length > 0 ? <ul>{doubts.map((d) => <li key={d}>{d}</li>)}</ul> : <p>The first message did not say enough, or a bank refused a request. The timeline shows how it was settled.</p>}
        </section>
      )}

      {c.edges && c.edges.length > 0 && <MoneyMap edges={c.edges} accounts={c.accounts ?? []} freezes={c.freezes ?? []} />}

      {c.links && c.links.length > 0 && (
        <section>
          <h2>Linked cases</h2>
          <ul>{c.links.map((l) => <li key={l.case_id + l.account_id}><a href={'#/case/' + l.case_id}>Case {l.case_id}</a>: {l.reason} ({l.account_id})</li>)}</ul>
        </section>
      )}

      <section>
        <h2>Decisions and reasons</h2>
        {c.decisions?.map((d) => <DecisionCard key={d.id} d={d} canCorrect={user.role === 'OFFICER'} onSaved={reload} />) ?? <p className="muted">No decision yet.</p>}
      </section>

      <section>
        <h2>What was said</h2>
        {c.messages?.map((m) => <MessageCard key={m.message_id} m={m} />)}
        {c.to_caller && <div className="said ours"><h3>Our explanation to the caller</h3><p>{c.to_caller}</p></div>}
        {c.to_bank && <div className="said ours"><h3>Our report to the bank</h3><p>{c.to_bank}</p></div>}
      </section>

      <section>
        <h2>Step by step</h2>
        <ol className="timeline">
          {c.steps?.map((s, i) => <li key={i}><time>{time(s.at)}</time><div><strong>{s.summary}</strong>{s.result && <p>{s.result}</p>}</div></li>)}
        </ol>
      </section>
    </article>
  )
}

function DecisionCard({ d, canCorrect, onSaved }: { d: Decision; canCorrect: boolean; onSaved: () => void }) {
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState('')
  const [error, setError] = useState('')
  const save = () => api(`/decisions/${d.id}/correction`, 'POST', { reason }).then(() => { setOpen(false); setReason(''); onSaved() }, (e) => setError(e.message))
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

export function Replies() {
  const { data, error } = useLive<Message[]>('/replies', 5)
  return (
    <>
      <div className="title"><h1>Answers without a case</h1></div>
      <State error={error} loading={!data} />
      {data?.length === 0 && <p className="empty">No questions have been answered yet.</p>}
      {data?.map((m) => <MessageCard key={m.run + m.message_id + m.at} m={m} />)}
    </>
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
    <section>
      <h2>Where the money went</h2>
      <div className="map">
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
      <details>
        <summary>The same as a table</summary>
        <div className="scroll"><table>
          <thead><tr><th>Time</th><th>From</th><th>To</th><th className="n">Stolen part</th><th>Payment</th></tr></thead>
          <tbody>{edges.map((e) => <tr key={e.ref}><td>{time(e.at)}</td><td>{bankName(e.from_bank)} {e.from}</td><td>{e.to_bank === 'CASH' ? 'Cash' : `${bankName(e.to_bank)} ${e.to}`}</td><td className="n">{taka(e.stolen)}</td><td>{e.ref}</td></tr>)}</tbody>
        </table></div>
      </details>
      {freezes.length > 0 && (
        <div className="scroll"><table>
          <caption>Freezes</caption>
          <thead><tr><th>Freeze</th><th>Bank</th><th>Account</th><th className="n">Amount</th><th>State</th><th>Allowed by</th></tr></thead>
          <tbody>{freezes.map((f) => <tr key={f.freeze_id}><td>{f.freeze_id}</td><td>{bankName(f.bank)}</td><td>{f.account_id}</td><td className="n">{taka(f.amount)}</td>
            <td>{say(f.status)}, {say(f.kind)}{f.kind === 'TEMPORARY' && f.status === 'ACTIVE' && f.ends_at && ` until ${time(f.ends_at)}`}</td><td>{f.basis}</td></tr>)}</tbody>
        </table></div>
      )}
    </section>
  )
}
