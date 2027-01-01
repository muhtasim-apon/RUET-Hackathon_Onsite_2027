import { useState, type FormEvent } from 'react'
import { api, type User } from './api'
import { bankName } from './words'

export function SignIn({ onDone }: { onDone: (user: User) => void }) {
  const [isNew, setIsNew] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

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
        <h1>Golden Hour</h1>
        <p>Stolen money crosses banks in minutes. This service follows it, asks the right bank to freeze it, and writes down why.</p>
      </section>
      <form className="panel" onSubmit={submit}>
        <h2>{isNew ? 'Sign up your bank' : 'Sign in'}</h2>
        {isNew && (
          <label>Your bank
            <select name="bank" required defaultValue="">
              <option value="" disabled>Choose a bank</option>
              {['BCB', 'DOEL', 'NEON', 'OHB', 'SKY'].map((b) => <option key={b} value={b}>{bankName(b)}</option>)}
            </select>
          </label>
        )}
        <label>Email <input name="email" type="email" autoComplete="username" required /></label>
        <label>Password
          <input name="password" type="password" autoComplete={isNew ? 'new-password' : 'current-password'} minLength={isNew ? 10 : undefined} required />
          {isNew && <small>At least 10 characters</small>}
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button disabled={busy}>{busy ? 'One moment...' : isNew ? 'Sign up' : 'Sign in'}</button>
        <button type="button" className="link" onClick={() => { setIsNew(!isNew); setError('') }}>
          {isNew ? 'I already have an account' : 'New bank? Sign up'}
        </button>
      </form>
    </div>
  )
}

export function Waiting({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const suspended = user.status === 'SUSPENDED' || user.bank_status === 'SUSPENDED'
  return (
    <div className="center">
      <h1>{suspended ? 'Access is suspended' : 'Waiting for approval'}</h1>
      <p>{suspended
        ? `The access of ${user.bank_name} is suspended. Your customers' cases are still handled.`
        : `Your sign-up for ${user.bank_name} was received. An admin has to approve it. This page opens by itself when that happens.`}</p>
      <button onClick={onSignOut}>Sign out</button>
    </div>
  )
}
