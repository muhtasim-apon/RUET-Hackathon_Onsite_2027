import '@fontsource/ibm-plex-sans/latin-400.css'
import '@fontsource/ibm-plex-sans/latin-500.css'
import '@fontsource/ibm-plex-sans/latin-600.css'
import '@fontsource/noto-sans-bengali/400.css'
import '@fontsource/noto-sans-bengali/600.css'
import { StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Banks, Cost, Failures, Officers, Runs } from './Admin'
import { api, useLive, type CaseRow, type Overview, type User } from './api'
import { CaseList, CasePage, Replies, urgentNow } from './Cases'
import { Home } from './Home'
import { Know } from './Know'
import { Documents, Notices } from './Library'
import { forgetFilters } from './List'
import { Logo, SignIn, Waiting } from './SignIn'
import { Avatar, Icon, Toast, type IconName } from './ui'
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

  if (route === '/know-more') return <Know />
  if (user === undefined) return <p className="center muted">{problem || 'Loading...'}</p>
  if (user === null) return <SignIn onDone={setUser} />
  const signOut = () => api('/signout', 'POST').then(() => { forgetFilters(); location.hash = '/'; setUser(null) })
  if (user.role !== 'ADMIN' && (user.status !== 'APPROVED' || user.bank_status !== 'APPROVED')) return <Waiting user={user} onSignOut={signOut} />
  return <Portal user={user} problem={problem} onSignOut={signOut} />
}

type Link = { to: string; name: string; icon: IconName; badge?: number }

function Portal({ user, problem, onSignOut }: { user: User; problem: string; onSignOut: () => void }) {
  const route = useRoute()
  const [drawer, setDrawer] = useState(false) // the menu on a phone
  const [narrow, setNarrow] = useState(false) // the menu on a laptop, icons only
  const admin = user.role === 'ADMIN'
  const caseId = route.match(/^\/case\/(\d+)$/)?.[1]
  const cases = useLive<CaseRow[]>('/cases', route === '/' || route === '/cases' ? 3 : 15)
  const overview = useLive<Overview>(admin ? '/admin/overview' : null, route === '/cases' || caseId ? 15 : 3)
  const o = { overview: overview.data, error: overview.error, reload: overview.reload }

  const groups: [string, Link[]][] = [
    ['Watch', [
      { to: '/', name: 'Overview', icon: 'home' },
      { to: '/cases', name: 'Cases', icon: 'cases', badge: cases.data?.filter(urgentNow).length },
      { to: '/replies', name: 'Answers', icon: 'answers' },
    ]],
    ...(admin ? [
      ['Manage', [
        { to: '/banks', name: 'Banks', icon: 'banks' },
        { to: '/officers', name: 'Bank officers', icon: 'people', badge: overview.data?.users.filter((u) => u.status === 'PENDING').length },
      ]],
      ['Service', [
        { to: '/runs', name: 'Runs', icon: 'runs' },
        { to: '/cost', name: 'AI cost', icon: 'cost' },
        { to: '/failures', name: 'Failures', icon: 'failures' },
      ]],
    ] as [string, Link[]][] : []),
    ['Library', [
      ...(admin ? [] : [{ to: '/notices', name: 'Notices', icon: 'notices' } as Link]),
      { to: '/documents', name: 'Documents', icon: 'documents' },
    ]],
  ]
  const at = caseId ? '/cases' : route
  const here = groups.flatMap(([, links]) => links).find((l) => l.to === at)
  const name = caseId ? `Case ${caseId}` : here?.name ?? 'Overview'
  useEffect(() => { document.title = `${name} - Golden Hour` }, [name])
  useEffect(() => { setDrawer(false) }, [route])
  useEffect(() => {
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape') setDrawer(false) }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [])

  const page = caseId ? <CasePage key={caseId} id={caseId} user={user} />
    : route === '/cases' ? <CaseList user={user} cases={cases.data} error={cases.error} />
    : route === '/replies' ? <Replies user={user} />
    : route === '/documents' ? <Documents />
    : route === '/notices' && !admin ? <Notices />
    : route === '/banks' && admin ? <Banks {...o} />
    : route === '/officers' && admin ? <Officers {...o} />
    : route === '/runs' && admin ? <Runs {...o} />
    : route === '/cost' && admin ? <Cost {...o} />
    : route === '/failures' && admin ? <Failures {...o} />
    : <Home user={user} cases={cases.data} overview={overview.data} error={cases.error ?? overview.error} reload={overview.reload} />
  const role = admin ? 'Administrator' : 'Bank officer'
  return (
    <div className={`app${narrow ? ' narrow' : ''}${drawer ? ' drawer' : ''}`}>
      <div className="shade" onClick={() => setDrawer(false)} />
      <aside id="menu">
        <a className="brand" href="#/"><Logo /><span>Golden Hour</span></a>
        <nav aria-label="Main">
          {groups.map(([group, links]) => (
            <div key={group}>
              <h2>{group}</h2>
              {links.map((l) => (
                <a key={l.to} href={'#' + l.to} title={narrow ? l.name : undefined} aria-current={at === l.to ? 'page' : undefined}>
                  <Icon name={l.icon} /><span>{l.name}</span>{!!l.badge && <b title={l.to === '/cases' ? 'Urgent now' : 'Waiting for approval'}>{l.badge}</b>}
                </a>
              ))}
            </div>
          ))}
        </nav>
        <button className="fold" onClick={() => setNarrow(!narrow)} aria-label={narrow ? 'Widen the menu' : 'Narrow the menu'} aria-expanded={!narrow}><Icon name="side" /><span>Narrow the menu</span></button>
      </aside>
      <div className="main">
        <header className="top">
          <button className="plain burger" onClick={() => setDrawer(!drawer)} aria-label="Menu" aria-expanded={drawer} aria-controls="menu"><Icon name="menu" /></button>
          <strong>{name}</strong>
          <span className="space" />
          <span className="link-state"><i className={problem || cases.error ? 'dot off' : 'dot on'} />{problem || cases.error ? 'No connection' : 'Up to date'}</span>
          <button className="me" popoverTarget="me"><Avatar /><span><strong>{admin ? 'Admin' : user.bank_name}</strong><small>{role}</small></span></button>
          <div id="me" popover="auto" className="memenu">
            <Avatar large /><strong>{user.email}</strong><small>{role}{!admin && `, ${user.bank_name}`}</small>
            <button className="quiet" onClick={onSignOut}><Icon name="out" />Sign out</button>
          </div>
        </header>
        {problem && <p className="banner" role="status">{problem}</p>}
        <main key={route}>{page}</main>
      </div>
      <Toast />
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>)
