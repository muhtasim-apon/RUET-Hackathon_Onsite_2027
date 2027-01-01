import '@fontsource/noto-sans-bengali/400.css'
import '@fontsource/noto-sans-bengali/600.css'
import { StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Admin } from './Admin'
import { api, type User } from './api'
import { CaseList, CasePage, Replies } from './Cases'
import { Documents, Notices } from './Library'
import { SignIn, Waiting } from './SignIn'
import './style.css'

function useRoute() {
  const [hash, setHash] = useState(location.hash.slice(1) || '/')
  useEffect(() => {
    const changed = () => { setHash(location.hash.slice(1) || '/'); scrollTo(0, 0) }
    addEventListener('hashchange', changed)
    return () => removeEventListener('hashchange', changed)
  }, [])
  return hash
}

function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [problem, setProblem] = useState('')
  const route = useRoute()

  const refresh = () => api<User | null>('/me').then((u) => { setUser(u); setProblem('') }, (e) => setProblem(e.message))
  useEffect(() => {
    refresh()
    const timer = setInterval(refresh, 10_000) // an approval or a suspension shows up without a reload
    return () => clearInterval(timer)
  }, [])

  if (user === undefined) return <p className="center muted">{problem || 'Loading...'}</p>
  if (user === null) return <SignIn onDone={setUser} />
  const signOut = () => api('/signout', 'POST').then(() => { location.hash = '/'; setUser(null) })
  const admin = user.role === 'ADMIN'
  if (!admin && (user.status !== 'APPROVED' || user.bank_status !== 'APPROVED')) return <Waiting user={user} onSignOut={signOut} />

  const links = admin
    ? [['/', 'Overview'], ['/cases', 'Cases'], ['/replies', 'Answers'], ['/documents', 'Documents']]
    : [['/', 'Cases'], ['/replies', 'Answers'], ['/notices', 'Notices'], ['/documents', 'Documents']]
  const caseId = route.match(/^\/case\/(\d+)$/)?.[1]
  const home = admin ? <Admin /> : <CaseList user={user} />
  const page = caseId ? <CasePage id={caseId} user={user} />
    : route === '/cases' ? <CaseList user={user} />
    : route === '/replies' ? <Replies />
    : route === '/documents' ? <Documents />
    : route === '/notices' && !admin ? <Notices />
    : home
  return (
    <>
      <header>
        <a className="brand" href="#/">Golden Hour</a>
        <nav aria-label="Main">
          {links.map(([to, name]) => <a key={to} href={'#' + to} aria-current={route === to ? 'page' : undefined}>{name}</a>)}
        </nav>
        <span className="who">{admin ? 'Admin' : user.bank_name}</span>
        <button className="quiet" onClick={signOut}>Sign out</button>
      </header>
      {problem && <p className="banner" role="status">{problem}</p>}
      <main>{page}</main>
    </>
  )
}

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>)
