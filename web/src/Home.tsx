import { useState, type ReactNode } from 'react'
import type { CaseRow, Overview, User } from './api'
import { BankPopup, costOf, FailurePopup } from './Admin'
import { CasePopup, isTheft, status, tone, urgentNow } from './Cases'
import { preset } from './List'
import { Icon, MoneyBar, State, type IconName } from './ui'
import { bankName, date, say, taka, usd } from './words'

type Props = { user: User; cases: CaseRow[] | null; overview: Overview | null; error: { message: string } | null; reload: () => void }

const count = <T,>(items: T[], of: (t: T) => string) => {
  const sums = new Map<string, number>()
  items.forEach((i) => sums.set(of(i), (sums.get(of(i)) ?? 0) + 1))
  return [...sums].sort((a, b) => b[1] - a[1])
}
const total = (cases: CaseRow[]) => cases.filter(isTheft).reduce((t, c) => ({ loss: t.loss + c.loss, held: t.held + c.frozen, gone: t.gone + c.cashed_out }), { loss: 0, held: 0, gone: 0 })

/** Opens a list with filters already set. */
const Goto = ({ to, view, className, children }: { to: string; view?: Parameters<typeof preset>[1]; className?: string; children: ReactNode }) =>
  <a className={className} href={'#/' + to} onClick={() => preset(to, view ?? {})}>{children}</a>

const Tile = ({ to, view, kind, icon, name, value, note }: { to: string; view?: Parameters<typeof preset>[1]; kind: string; icon: IconName; name: string; value: ReactNode; note: string }) => (
  <Goto to={to} view={view} className={'tile ' + kind}><span className="name">{name}<Icon name={icon} /></span><strong>{value}</strong><small>{note}</small></Goto>
)

export function Home({ user, cases, overview, error, reload }: Props) {
  const [run, setRun] = useState('')
  const [opened, setOpened] = useState('')
  const admin = user.role === 'ADMIN'
  if (!cases || (admin && !overview)) return <div className="page"><State error={error} loading={!error} /></div>

  const runs = [...new Set(cases.map((c) => c.run))]
  const shown = cases.filter((c) => !run || c.run === run)
  const picks: Record<string, string> = run ? { Run: run } : {}
  const sum = total(shown)
  const open = shown.filter((c) => c.state !== 'CLOSED')
  const urgent = shown.filter(urgentNow)
  const unsure = shown.filter((c) => c.unsure)
  const attention = [...urgent, ...unsure.filter((c) => !urgentNow(c))].slice(0, 6)
  const results = count(shown, status)
  const byRun = runs.map((r) => ({ run: r, ...total(cases.filter((c) => c.run === r)) })).filter((r) => r.loss > 0 && (!run || r.run === run)).slice(0, 7)
  const most = Math.max(...byRun.map((r) => r.loss), 1)
  const going = overview?.runs.find((r) => r.status === 'RUNNING' || r.status === 'JOINING')
  const close = () => setOpened('')
  const openCase = shown.find((c) => 'case' + c.id === opened)
  const openBank = overview?.banks.find((b) => 'bank' + b.bank === opened)
  const openFailure = overview?.failures.find((f) => 'fail' + f.at + f.what === opened)
  const calls = overview?.models.reduce((n, m) => n + m.calls, 0) ?? 0

  return (
    <div className="page">
      <div className="title">
        <div><h1>Overview</h1><p className="muted">{admin ? 'All five banks, across every run.' : `Everything that touches ${user.bank_name}.`}</p></div><span className="space" />
        <label className="inline">Run <select value={run} onChange={(e) => setRun(e.target.value)}><option value="">All runs</option>{runs.map((r) => <option key={r}>{r}</option>)}</select></label>
      </div>
      <State error={error} />

      <section className="hero">
        <div>
          <p>Stolen money held</p>
          <p className="big">{sum.loss ? `${Math.round((sum.held / sum.loss) * 100)}%` : 'No theft reported'}</p>
          {sum.loss > 0 && <p>{taka(sum.held)} of {taka(sum.loss)} in {shown.filter(isTheft).length} cases{cases.length >= 300 && ', among the newest 300'}</p>}
        </div>
        {sum.loss > 0 && <div><MoneyBar {...sum} legend /></div>}
        {overview && <p className="live">{going ? <><i className="pulse" />{going.run}: {say(going.status).toLowerCase()}, {going.banks.length} banks connected</> : 'No run is active now'}</p>}
      </section>

      <div className="tiles">
        <Tile to="cases" view={{ tab: 'Urgent', picks }} kind="red" icon="failures" name="Urgent now" value={urgent.length} note="Money can still move" />
        <Tile to="cases" view={{ tab: 'Open', picks }} kind="blue" icon="cases" name="Open cases" value={open.length} note={`of ${shown.length} in total`} />
        {overview ? (
          <>
            <Tile to="officers" view={{ tab: 'Waiting' }} kind="gold" icon="people" name="Waiting for approval" value={overview.users.filter((u) => u.status === 'PENDING').length} note={`of ${overview.users.length} bank officers`} />
            <Tile to="cost" kind="violet" icon="cost" name="AI cost for each case" value={costOf(overview).perCase} note={`${usd(costOf(overview).total)} for ${calls.toLocaleString('en-US')} requests`} />
          </>
        ) : (
          <>
            <Tile to="cases" view={{ tab: 'Needs attention', picks }} kind="gold" icon="answers" name="We were unsure" value={unsure.length} note="Worth a second look" />
            <Tile to="cases" view={{ tab: 'Closed', picks }} kind="violet" icon="lock" name="Closed cases" value={shown.length - open.length} note={`${shown.filter((c) => c.outcome === 'RECOVERED').length} with all money held`} />
          </>
        )}
      </div>

      <div className="columns wideleft">
        <section className="card">
          <h2>Needs attention</h2>
          {attention.length === 0 ? <p className="empty">Nothing needs attention.</p> : (
            <ul className="lines">{attention.map((c) => (
              <li key={c.id}><button onClick={() => setOpened('case' + c.id)}>
                <span className={'tag ' + (urgentNow(c) ? 'bad' : 'warn')}>{urgentNow(c) ? 'Urgent' : 'Unsure'}</span>
                <span className="grow"><strong>{say(c.matter) || 'New report'}</strong><small>Case {c.id}, {c.banks.map(bankName).join(', ')}</small></span>
                <span className="n">{c.loss > 0 && taka(c.loss)}<small>{status(c)}</small></span><Icon name="next" />
              </button></li>
            ))}</ul>
          )}
          <Goto to="cases" view={{ tab: 'Needs attention', picks }} className="all">See all of them</Goto>
        </section>

        <section className="card">
          <h2>How cases stand</h2>
          {results.length === 0 ? <p className="empty">No cases yet.</p> : (
            <ul className="bars">{results.map(([name, n]) => {
              const sample = shown.find((c) => status(c) === name)!
              return (
                <li key={name}><Goto to="cases" view={{ picks: { ...picks, State: name } }}>
                  <span>{name}</span><b>{n}</b><i className={tone(sample)} style={{ width: `${(n / results[0][1]) * 100}%` }} />
                </Goto></li>
              )
            })}</ul>
          )}
        </section>
      </div>

      {byRun.length > 0 && (
        <section className="card">
          <h2>Stolen money in each run</h2>
          <p className="key"><span><i className="held" />Held</span><span><i className="moving" />Not held</span><span><i className="gone" />Taken out as cash</span></p>
          <ul className="runbars">{byRun.map((r) => (
            <li key={r.run}><Goto to="cases" view={{ picks: { Run: r.run } }}>
              <span>{r.run}</span><span className="track"><span style={{ width: `${(r.loss / most) * 100}%` }}><MoneyBar loss={r.loss} held={r.held} gone={r.gone} /></span></span><b>{taka(r.loss)}</b>
            </Goto></li>
          ))}</ul>
        </section>
      )}

      {overview && (
        <div className="columns">
          <section className="card">
            <h2>Banks</h2>
            <ul className="lines">{overview.banks.map((b) => (
              <li key={b.bank}><button onClick={() => setOpened('bank' + b.bank)}>
                <span className={'monogram ' + b.bank}>{b.bank}</span>
                <span className="grow"><strong>{b.name}</strong><small><i className={b.connected ? 'dot on' : 'dot'} />{b.connected ? 'Connected' : 'Not connected'}, {b.open} open of {b.cases} cases</small></span>
                <span className="n">{taka(b.frozen)}<small>held</small></span><Icon name="next" />
              </button></li>
            ))}</ul>
            <Goto to="banks" className="all">Manage banks</Goto>
          </section>
          <section className="card">
            <h2>Latest failures</h2>
            {overview.failures.length === 0 ? <p className="empty">Nothing has failed.</p> : (
              <ul className="lines">{overview.failures.slice(0, 5).map((f, i) => (
                <li key={i}><button onClick={() => setOpened('fail' + f.at + f.what)}>
                  <span className="grow"><strong>{f.what}</strong><small>{date(f.at)}, {f.run}</small></span><span className="tag calm">{f.state}</span><Icon name="next" />
                </button></li>
              ))}</ul>
            )}
            <Goto to="failures" className="all">See all failures</Goto>
          </section>
        </div>
      )}

      {openCase && <CasePopup c={openCase} user={user} onClose={close} />}
      {openBank && <BankPopup b={openBank} overview={overview!} reload={reload} onClose={close} />}
      {openFailure && <FailurePopup f={openFailure} onClose={close} />}
    </div>
  )
}
