import { useState, type FormEvent } from 'react'
import { api, type User } from './api'
import { Network } from './Network'
import { Icon } from './ui'
import { bankName } from './words'

const members = ['BCB', 'DOEL', 'NEON', 'OHB', 'SKY']

export const Logo = () => <svg className="logo" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="13" /><path className="hour" d="M16 3a13 13 0 0 1 13 13" /><path d="M16 9v7l5 3" /></svg>

/** A clock face behind the form. The gold part is the first hour after a theft. */
const Dial = () => (
  <svg className="dial" viewBox="0 0 400 400" aria-hidden="true">
    <circle cx="200" cy="200" r="186" /><circle cx="200" cy="200" r="128" />
    {Array.from({ length: 60 }, (_, i) => <path key={i} className={i % 5 ? 'tick' : 'tick hour'} d={i % 5 ? 'M200 23v7' : 'M200 22v15'} transform={`rotate(${i * 6} 200 200)`} />)}
    <circle className="gold" cx="200" cy="200" r="186" pathLength="100" />
    <path className="hand" d="M200 200V34" />
  </svg>
)

export function SignIn({ onDone }: { onDone: (user: User) => void }) {
  const [isNew, setIsNew] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [shown, setShown] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = Object.fromEntries(new FormData(event.currentTarget))
    setBusy(true)
    setError('')
    try {
      onDone(await api<User>(isNew ? '/signup' : '/signin', 'POST', form))
    } catch (e) {
      setError((e as Error).message)
      setBusy(false)
    }
  }

  return (
    <div className="signin">
      <section className="pitch">
        <Network />
        <p className="brand"><Logo /><span>Golden Hour</span></p>
        <div>
          <h1>Stolen money crosses banks in minutes.</h1>
          <p>This service follows it, asks the right bank to freeze it, and writes down why.</p>
          <p className="key"><span><i className="gone" />Stolen payment</span><span><i className="trace" />Our trace</span><span><i className="held" />Frozen</span></p>
          <a className="button knowmore" href="#/know-more">Know more<Icon name="next" /></a>
        </div>
      </section>
      <div className="entry">
        <Dial />
        <form className="form" onSubmit={submit}>
          <div className={isNew ? 'switch second' : 'switch'} role="group" aria-label="Sign in or sign up">
            <button type="button" aria-pressed={!isNew} onClick={() => { setIsNew(false); setError('') }}>Sign in</button>
            <button type="button" aria-pressed={isNew} onClick={() => { setIsNew(true); setError('') }}>New bank</button>
          </div>
          <div>
            <h2>{isNew ? 'Sign up your bank' : 'Welcome back'}</h2>
            <p className="muted">{isNew ? 'An admin approves every new bank officer.' : 'For bank fraud officers and administrators.'}</p>
          </div>
          {isNew && (
            <label>Your bank
              <span className="field"><Icon name="banks" />
                <select name="bank" required defaultValue="">
                  <option value="" disabled>Choose a bank</option>
                  {members.map((b) => <option key={b} value={b}>{bankName(b)}</option>)}
                </select>
              </span>
            </label>
          )}
          <label>Email
            <span className="field"><Icon name="mail" /><input name="email" type="email" autoComplete="username" placeholder="you@yourbank.com" required /></span>
          </label>
          <div className="secret">
            <label htmlFor="password">Password</label>
            <span className="field"><Icon name="lock" />
              <input id="password" name="password" type={shown ? 'text' : 'password'} autoComplete={isNew ? 'new-password' : 'current-password'} minLength={isNew ? 10 : undefined} aria-describedby={isNew ? 'rule' : undefined} required />
              <button type="button" className="plain" onClick={() => setShown(!shown)} aria-pressed={shown} aria-label="Show the password"><Icon name={shown ? 'hidden' : 'eye'} /></button>
            </span>
            {isNew && <small id="rule">At least 10 characters</small>}
          </div>
          {error && <p className="error" role="alert">{error}</p>}
          <button className="go-in" disabled={busy}>{busy ? 'One moment...' : isNew ? 'Sign up' : 'Sign in'}{!busy && <Icon name="next" />}</button>
          <div className="members">
            <p>Each bank sees only the cases it is part of</p>
            <div>{members.map((b) => <span key={b} className={'monogram ' + b} title={bankName(b)}>{b}</span>)}</div>
          </div>
        </form>
      </div>
    </div>
  )
}

export function Waiting({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const suspended = user.status === 'SUSPENDED' || user.bank_status === 'SUSPENDED'
  return (
    <div className="center card">
      <Logo />
      <h1>{suspended ? 'Access is suspended' : 'Waiting for approval'}</h1>
      <p>{suspended
        ? `The access of ${user.bank_name} is suspended. Your customers' cases are still handled.`
        : `Your sign-up for ${user.bank_name} was received. An admin has to approve it. This page opens by itself when that happens.`}</p>
      <button onClick={onSignOut}>Sign out</button>
    </div>
  )
}
