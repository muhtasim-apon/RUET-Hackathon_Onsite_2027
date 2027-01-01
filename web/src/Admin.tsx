import { useState } from 'react'
import { api, useLive, type Overview } from './api'
import { State } from './Cases'
import { bankName, date, say, taka, usd } from './words'

export function Admin() {
  const { data, error, reload } = useLive<Overview>('/admin/overview')
  const [problem, setProblem] = useState('')
  if (!data) return <State error={error} loading />
  const set = (path: string, status: string) => api('/admin/' + path, 'POST', { status }).then(() => { setProblem(''); reload() }, (e) => setProblem(e.message))
  const cost = data.models.reduce((n, m) => n + m.cost_usd, 0)
  const cases = data.runs.reduce((n, r) => n + r.cases, 0)
  const live = data.runs.filter((r) => r.status === 'RUNNING')
  const waiting = data.users.filter((u) => u.status === 'PENDING')
  return (
    <>
      <div className="title"><h1>Overview</h1>{live.length > 0 && <span className="tag open">{live.map((r) => r.run).join(', ')} running</span>}</div>
      <State error={error} />
      {problem && <p className="error" role="alert">{problem}</p>}
      <dl className="figures">
        <div><dt>LLM cost in total</dt><dd>{usd(cost)}</dd></div>
        <div><dt>LLM cost for each case</dt><dd>{cases ? usd(cost / cases) : 'No cases yet'}</dd></div>
        <div><dt>Cases</dt><dd>{cases}</dd></div>
        <div><dt>Waiting for approval</dt><dd>{waiting.length}</dd></div>
      </dl>

      <section>
        <h2>Banks</h2>
        <div className="scroll"><table>
          <thead><tr><th>Bank</th><th>Portal access</th><th>In the newest run</th><th className="n">Cases</th><th className="n">Open</th><th className="n">Money held</th><th /></tr></thead>
          <tbody>{data.banks.map((b) => (
            <tr key={b.bank}>
              <td><strong>{b.name}</strong></td><td>{say(b.status)}</td><td>{b.connected ? 'Connected' : 'Not connected'}</td>
              <td className="n">{b.cases}</td><td className="n">{b.open}</td><td className="n">{taka(b.frozen)}</td>
              <td>{b.status === 'APPROVED' ? <button className="quiet" onClick={() => set('banks/' + b.bank, 'SUSPENDED')}>Suspend</button>
                : b.status !== 'NONE' && <button onClick={() => set('banks/' + b.bank, 'APPROVED')}>Approve</button>}</td>
            </tr>
          ))}</tbody>
        </table></div>
        <p className="muted small">A suspended bank cannot sign in. Its customers' cases are still handled.</p>
      </section>

      {data.users.length > 0 && (
        <section>
          <h2>Bank officers</h2>
          <div className="scroll"><table>
            <thead><tr><th>Email</th><th>Bank</th><th>State</th><th /></tr></thead>
            <tbody>{data.users.map((u) => (
              <tr key={u.id}><td>{u.email}</td><td>{bankName(u.bank)}</td><td>{say(u.status)}</td>
                <td>{u.status === 'APPROVED' ? <button className="quiet" onClick={() => set('users/' + u.id, 'SUSPENDED')}>Suspend</button>
                  : <button onClick={() => set('users/' + u.id, 'APPROVED')}>Approve</button>}</td></tr>
            ))}</tbody>
          </table></div>
        </section>
      )}

      <section>
        <h2>LLM cost</h2>
        {data.models.length === 0 ? <p className="empty">No model has been asked yet.</p> : (
          <div className="scroll"><table>
            <thead><tr><th>Model</th><th>Used to</th><th className="n">Requests</th><th className="n">Failed</th><th className="n">Tokens</th><th className="n">Average time</th><th className="n">Cost</th></tr></thead>
            <tbody>{data.models.map((m) => (
              <tr key={m.model + m.purpose}><td>{m.model}</td><td>{m.purpose}</td><td className="n">{m.calls}</td><td className="n">{m.failed}</td>
                <td className="n">{m.tokens.toLocaleString('en-US')}</td><td className="n">{(m.avg_ms / 1000).toFixed(1)} s</td><td className="n">{usd(m.cost_usd)}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </section>

      <section>
        <h2>Runs</h2>
        {data.runs.length === 0 ? <p className="empty">No run has started yet.</p> : (
          <div className="scroll"><table>
            <thead><tr><th>Run</th><th>State</th><th>Started</th><th>Banks</th><th className="n">Messages</th><th className="n">Cases</th><th className="n">Stolen</th><th className="n">Held</th><th className="n">LLM</th></tr></thead>
            <tbody>{data.runs.map((r) => (
              <tr key={r.env + r.run + r.created_at}><td>{r.run} <span className="muted">{r.env}</span></td><td>{say(r.status)}</td><td>{date(r.created_at)}</td><td>{r.banks.join(', ')}</td>
                <td className="n">{r.messages}</td><td className="n">{r.cases}</td><td className="n">{taka(r.loss)}</td><td className="n">{taka(r.frozen)}</td><td className="n">{usd(r.cost_usd)}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </section>

      <section>
        <h2>Failures</h2>
        {data.failures.length === 0 ? <p className="empty">Nothing has failed.</p> : (
          <div className="scroll"><table>
            <thead><tr><th>When</th><th>Run</th><th>What</th><th>Detail</th><th>Now</th></tr></thead>
            <tbody>{data.failures.map((f, i) => <tr key={i}><td>{date(f.at)}</td><td>{f.run}</td><td>{f.what}</td><td className="detail">{f.detail}</td><td>{f.state}</td></tr>)}</tbody>
          </table></div>
        )}
      </section>
    </>
  )
}
