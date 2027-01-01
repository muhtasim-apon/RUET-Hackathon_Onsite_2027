import { api, type Overview, type User } from './api'
import { Columns, Ring, sums } from './Graphs'
import { List, preset } from './List'
import { Avatar, Facts, Icon, MoneyBar, notify, Popup } from './ui'
import { bankName, date, say, taka, usd } from './words'

type Bank = Overview['banks'][number]
type Run = Overview['runs'][number]
type Model = Overview['models'][number]
type Failure = Overview['failures'][number]
type Props = { overview: Overview | null; error: { message: string } | null; reload: () => void }

const accessTone = (status: string) => ({ APPROVED: 'good', PENDING: 'warn', SUSPENDED: 'bad' })[status] ?? 'calm'
const Access = ({ status }: { status: string }) => <span className={'tag ' + accessTone(status)}>{say(status)}</span>
const Connected = ({ on }: { on: boolean }) => <span><i className={on ? 'dot on' : 'dot'} />{on ? 'Connected' : 'Not connected'}</span>

export function costOf(o: Overview) {
  const total = o.models.reduce((n, m) => n + m.cost_usd, 0)
  const cases = o.runs.reduce((n, r) => n + r.cases, 0)
  return { total, perCase: cases ? usd(total / cases) : 'No cases yet' }
}

/** Approve or suspend a bank ("banks/BCB") or an officer ("users/7"). */
const change = (path: string, name: string, status: 'APPROVED' | 'SUSPENDED', reload: () => void) =>
  api('/admin/' + path, 'POST', { status }).then(() => { notify(`${name}: ${say(status).toLowerCase()}.`); reload() }, (e) => notify(e.message, true))

function AccessButton({ path, name, status, reload }: { path: string; name: string; status: string; reload: () => void }) {
  if (status === 'NONE') return null
  return status === 'APPROVED'
    ? <button className="danger" onClick={() => change(path, name, 'SUSPENDED', reload)}><Icon name="lock" />Suspend access</button>
    : <button onClick={() => change(path, name, 'APPROVED', reload)}>Approve access</button>
}

const SeeCases = ({ picks }: { picks: Record<string, string> }) => <a className="button quiet" href="#/cases" onClick={() => preset('cases', { picks })}>See its cases</a>

export function BankPopup({ b, overview, reload, onClose }: { b: Bank; overview: Overview; reload: () => void; onClose: () => void }) {
  const officers = overview.users.filter((u) => u.bank === b.bank)
  return (
    <Popup title={b.name} note={<><Access status={b.status} /><Connected on={b.connected} /> in the newest run</>} onClose={onClose}
      actions={<><SeeCases picks={{ Bank: bankName(b.bank) }} /><AccessButton path={'banks/' + b.bank} name={b.name} status={b.status} reload={reload} /></>}>
      <div className="headline"><p><strong>{taka(b.frozen)}</strong> held for good at this bank</p></div>
      <Facts items={[['Cases', b.cases], ['Open', b.open], ['Closed', b.cases - b.open], ['Officers', officers.length]]} />
      <h3>Officers</h3>
      {officers.length === 0 ? <p className="empty">No officer has signed up yet.</p> : (
        <ul className="lines">{officers.map((u) => <li key={u.id}><div><Avatar /><span className="grow">{u.email}</span><Access status={u.status} /></div></li>)}</ul>
      )}
      <p className="muted">A suspended bank cannot sign in. Its customers' cases are still handled.</p>
    </Popup>
  )
}

export function Banks({ overview, error, reload }: Props) {
  return (
    <List id="banks" title="Banks" intro="Who may use the portal, and who takes part in the newest run." rows={overview?.banks} error={error} empty="No banks are known."
      rowKey={(b) => b.bank} text={(b) => `${b.name} ${b.bank} ${say(b.status)} ${b.connected ? 'Connected' : 'Not connected'}`}
      tabs={[['All', () => true], ['Waiting', (b) => b.status === 'PENDING'], ['Approved', (b) => b.status === 'APPROVED'], ['Suspended', (b) => b.status === 'SUSPENDED']]}
      columns={[
        { name: 'Bank', by: (b) => b.name, cell: (b) => <span className="who"><span className={'monogram ' + b.bank}>{b.bank}</span><strong>{b.name}</strong></span> },
        { name: 'Portal access', by: (b) => say(b.status), cell: (b) => <Access status={b.status} /> },
        { name: 'Newest run', by: (b) => (b.connected ? 0 : 1), cell: (b) => <Connected on={b.connected} /> },
        { name: 'Cases', num: true, by: (b) => b.cases, cell: (b) => b.cases },
        { name: 'Open', num: true, by: (b) => b.open, cell: (b) => b.open },
        { name: 'Money held', num: true, by: (b) => b.frozen, cell: (b) => taka(b.frozen) },
      ]}
      choices={[['Portal access', (b) => say(b.status)], ['Newest run', (b) => (b.connected ? 'Connected' : 'Not connected')], ['Cases', (b) => (b.open ? 'Has open cases' : 'No open case')]]}
      amount={['Money held', (b) => b.frozen]}
      graphs={(shown) => <Columns title="Money held at each bank" label={taka} items={shown.map((b) => [b.name, b.frozen])} />}
      open={(b, close) => <BankPopup b={b} overview={overview!} reload={reload} onClose={close} />} />
  )
}

export function Officers({ overview, error, reload }: Props) {
  return (
    <List<User> id="officers" title="Bank officers" intro="People who signed up for a bank. Someone new can do nothing until you approve them." rows={overview?.users} error={error} empty="No officer has signed up yet."
      rowKey={(u) => String(u.id)} text={(u) => `${u.email} ${bankName(u.bank)} ${u.bank} ${say(u.status)}`}
      tabs={[['All', () => true], ['Waiting', (u) => u.status === 'PENDING'], ['Approved', (u) => u.status === 'APPROVED'], ['Suspended', (u) => u.status === 'SUSPENDED']]}
      columns={[
        { name: 'Officer', by: (u) => u.email, cell: (u) => <span className="who"><Avatar /><strong>{u.email}</strong></span> },
        { name: 'Bank', by: (u) => bankName(u.bank), cell: (u) => bankName(u.bank) },
        { name: 'Access', by: (u) => say(u.status), cell: (u) => <Access status={u.status} /> },
        { name: 'Action', cell: (u) => u.status === 'PENDING' && <button onClick={() => change('users/' + u.id, u.email, 'APPROVED', reload)}>Approve</button> },
      ]}
      choices={[['Bank', (u) => bankName(u.bank)], ['Access', (u) => say(u.status)]]}
      open={(u, close) => (
        <Popup title={u.email} note={<Access status={u.status} />} onClose={close}
          actions={<AccessButton path={'users/' + u.id} name={u.email} status={u.status} reload={reload} />}>
          <div className="person"><Avatar large /><Facts items={[['Role', 'Bank officer'], ['Bank', bankName(u.bank)], ['Access of the bank', say(u.bank_status)], ['Number', u.id]]} /></div>
          <p className="muted">The first approval of a bank's officer also approves the bank. A suspended officer is refused at the next click.</p>
        </Popup>
      )} />
  )
}

export function Runs({ overview, error }: Props) {
  return (
    <List<Run> id="runs" title="Runs" intro="The newest 30 runs of the city." rows={overview?.runs} error={error} empty="No run has started yet."
      rowKey={(r) => r.env + r.run + r.created_at} text={(r) => `${r.run} ${r.env} ${say(r.status)} ${r.banks.map(bankName).join(' ')} ${r.banks.join(' ')}`}
      tabs={[['All', () => true], ['Running', (r) => r.status === 'RUNNING' || r.status === 'JOINING'], ['Ended', (r) => r.status === 'ENDED' || r.status === 'ABANDONED']]}
      columns={[
        { name: 'Run', by: (r) => r.run, cell: (r) => <><strong>{r.run}</strong><small>{r.env}</small></> },
        { name: 'State', by: (r) => say(r.status), cell: (r) => <span className={'tag ' + (r.status === 'RUNNING' ? 'open' : 'calm')}>{say(r.status)}</span> },
        { name: 'Started', by: (r) => r.created_at, cell: (r) => date(r.created_at) },
        { name: 'Banks', by: (r) => r.banks.length, cell: (r) => r.banks.join(', ') },
        { name: 'Messages', num: true, by: (r) => r.messages, cell: (r) => r.messages },
        { name: 'Cases', num: true, by: (r) => r.cases, cell: (r) => r.cases },
        { name: 'Amount', num: true, by: (r) => r.loss, cell: (r) => <>{taka(r.loss)}{r.loss > 0 && <MoneyBar loss={r.loss} held={r.frozen} />}</> },
        { name: 'Held', num: true, by: (r) => r.frozen, cell: (r) => taka(r.frozen) },
        { name: 'AI cost', num: true, by: (r) => r.cost_usd, cell: (r) => usd(r.cost_usd) },
      ]}
      choices={[['State', (r) => say(r.status)], ['Place', (r) => r.env], ['Bank', (r) => r.banks.map(bankName)]]}
      graphs={(shown) => <Columns title="Stolen money held, run by run" top={100} label={(n) => `${Math.round(n)}%`}
        items={shown.filter((r) => r.loss > 0).sort((a, b) => (a.created_at < b.created_at ? -1 : 1)).slice(-10).map((r) => [r.run, (r.frozen / r.loss) * 100, `${r.run}: ${taka(r.frozen)} of ${taka(r.loss)} held`])} />}
      when={(r) => r.created_at} amount={['Amount', (r) => r.loss]}
      open={(r, close) => (
        <Popup title={r.run} note={<span className="tag calm">{say(r.status)}</span>} onClose={close} actions={<SeeCases picks={{ Run: r.run }} />}>
          {r.loss > 0 && <div className="headline"><p><strong>{Math.round((r.frozen / r.loss) * 100)}%</strong> of {taka(r.loss)} is held</p>
            <MoneyBar loss={r.loss} held={r.frozen} legend /></div>}
          <Facts items={[['Started', date(r.created_at)], ['Place', r.env], ['Banks', r.banks.map(bankName).join(', ')], ['Messages', r.messages], ['Cases', r.cases], ['Held', taka(r.frozen)], ['AI cost', usd(r.cost_usd)], ['AI cost for each case', r.cases ? usd(r.cost_usd / r.cases) : '']]} />
        </Popup>
      )} />
  )
}

export function Cost({ overview, error }: Props) {
  const all = overview && costOf(overview)
  return (
    <List<Model> id="cost" title="AI cost" intro={all && `${usd(all.total)} in total. For each case: ${all.perCase}.`} rows={overview?.models} error={error} empty="No model has been asked yet."
      rowKey={(m) => m.model + m.purpose} text={(m) => `${m.model} ${m.purpose}`}
      columns={[
        { name: 'Model', by: (m) => m.model, cell: (m) => <strong>{m.model}</strong> },
        { name: 'Used to', by: (m) => m.purpose, cell: (m) => m.purpose },
        { name: 'Requests', num: true, by: (m) => m.calls, cell: (m) => m.calls.toLocaleString('en-US') },
        { name: 'Failed', num: true, by: (m) => m.failed, cell: (m) => m.failed },
        { name: 'Tokens', num: true, by: (m) => m.tokens, cell: (m) => m.tokens.toLocaleString('en-US') },
        { name: 'Average time', num: true, by: (m) => m.avg_ms, cell: (m) => (m.avg_ms / 1000).toFixed(1) + ' s' },
        { name: 'Cost', num: true, by: (m) => m.cost_usd, cell: (m) => <>{usd(m.cost_usd)}{all!.total > 0 && <span className="share" title={`${Math.round((m.cost_usd / all!.total) * 100)}% of the total`}><i style={{ width: `${(m.cost_usd / all!.total) * 100}%` }} /></span>}</> },
      ]}
      choices={[['Model', (m) => m.model], ['Used to', (m) => m.purpose], ['Failures', (m) => (m.failed ? 'Some failed' : 'None failed')]]}
      graphs={(shown, all) => {
        const calls = sums(shown, all, (m) => m.model, (m) => m.calls), time = new Map(sums(shown, all, (m) => m.model, (m) => m.calls * m.avg_ms))
        return <>
          <Ring title="Cost of each model" centre="in total" label={usd} items={sums(shown, all, (m) => m.model, (m) => m.cost_usd)} />
          <Columns title="Average time for one answer" label={(n) => n.toFixed(1) + ' s'} items={calls.filter(([, n]) => n > 0).map(([model, n]) => [model, time.get(model)! / n / 1000])} />
        </>
      }}
      open={(m, close) => (
        <Popup title={m.model} note={`Used to: ${m.purpose}`} onClose={close}>
          <div className="headline"><p><strong>{usd(m.cost_usd)}</strong>{all!.total > 0 && ` is ${Math.round((m.cost_usd / all!.total) * 100)}% of the total AI cost`}</p>
            {all!.total > 0 && <span className="share tall"><i style={{ width: `${(m.cost_usd / all!.total) * 100}%` }} /></span>}</div>
          <Facts items={[['Requests', m.calls.toLocaleString('en-US')], ['Failed', `${m.failed} (${Math.round((m.failed / m.calls) * 100)}%)`], ['Tokens', m.tokens.toLocaleString('en-US')], ['Tokens for each request', Math.round(m.tokens / m.calls).toLocaleString('en-US')], ['Average time', (m.avg_ms / 1000).toFixed(1) + ' s'], ['Cost for each request', '$' + (m.cost_usd / m.calls).toFixed(5)]]} />
        </Popup>
      )} />
  )
}

const failureTone = (state: string) => (state === 'Gave up' || state === 'Refused' ? 'bad' : state === 'Solved' ? 'good' : 'warn')

export const FailurePopup = ({ f, onClose }: { f: Failure; onClose: () => void }) => (
  <Popup title={f.what} note={<span className={'tag ' + failureTone(f.state)}>{f.state}</span>} onClose={onClose}>
    <Facts items={[['When', date(f.at)], ['Run', f.run], ['Now', f.state]]} />
    <h3>Detail</h3><p className="text">{f.detail || 'Nothing more was recorded.'}</p>
  </Popup>
)

export function Failures({ overview, error }: Props) {
  return (
    <List<Failure> id="failures" title="Failures" intro="The newest 60 things that went wrong, and how each one stands." rows={overview?.failures} error={error} empty="Nothing has failed."
      rowKey={(f) => f.at + f.what + f.detail} text={(f) => `${f.what} ${f.detail} ${f.run} ${f.state}`}
      columns={[
        { name: 'What', by: (f) => f.what, cell: (f) => <strong>{f.what}</strong> },
        { name: 'Detail', cell: (f) => <span className="clip">{f.detail}</span> },
        { name: 'Now', by: (f) => f.state, cell: (f) => <span className={'tag ' + failureTone(f.state)}>{f.state}</span> },
        { name: 'When', by: (f) => f.at, cell: (f) => date(f.at) },
        { name: 'Run', by: (f) => f.run, cell: (f) => f.run },
      ]}
      choices={[['Kind', (f) => f.what.split(' ')[0]], ['What', (f) => f.what], ['Now', (f) => f.state], ['Run', (f) => f.run]]} when={(f) => f.at}
      graphs={(shown, all) => <>
        <Ring title="How they stand now" centre="in total" label={String} items={sums(shown, all, (f) => f.state)} />
        <Ring title="What failed" centre="in total" label={String} items={sums(shown, all, (f) => f.what)} />
      </>}
      open={(f, close) => <FailurePopup f={f} onClose={close} />} />
  )
}
