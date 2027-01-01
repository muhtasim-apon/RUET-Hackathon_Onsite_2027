import { useEffect, useRef, useState, type ReactNode } from 'react'
import benchmark from './diagrams/ai-benchmark.svg'
import aiCost from './diagrams/ai-cost.svg'
import fallback from './diagrams/ai-fallback.svg'
import business from './diagrams/business-model.svg'
import existing from './diagrams/existing-solutions.svg'
import failure from './diagrams/failure-and-recovery.svg'
import decision from './diagrams/freeze-decision.svg'
import life from './diagrams/life-of-a-freeze.svg'
import llmCost from './diagrams/llm-cost-comparison.svg'
import architecture from './diagrams/system-architecture.svg'
import design from './diagrams/why-this-design.svg'
import { Network } from './Network'
import { Logo } from './SignIn'
import { Icon } from './ui'

// The public page behind "Know more". It needs no account and no server.

type Figure = { title: string; line: string; src: string; wide?: [number, number] }
type Part = { id: string; name: string; title: string; line: string; figures: Figure[] }

const parts: Part[] = [
  { id: 'how', name: 'How it works', title: 'From a message to a freeze', line: 'One program follows the money through every bank on its way.', figures: [
    { title: 'System architecture', line: 'One Go program and one database. AI models stay outside and never decide.', src: architecture, wide: [1940, 1065] },
  ] },
  { id: 'decisions', name: 'Decisions', title: 'How we decide', line: 'A wrong freeze hurts a real person, so every step has a reason.', figures: [
    { title: 'Freeze decision', line: 'Four questions stand between a suspicion and a freeze.', src: decision },
    { title: 'Life of a freeze', line: 'Hold the money quickly, then make it permanent with full proof.', src: life },
    { title: 'Why we chose this design', line: 'The problem, our choice, and what we rejected.', src: design },
  ] },
  { id: 'safety', name: 'When things fail', title: 'It keeps working when something breaks', line: 'Banks, AI companies and servers all fail at times. Each failure has a planned answer.', figures: [
    { title: 'AI fallback', line: 'Three AI companies, then plain code.', src: fallback },
    { title: 'Failure and recovery', line: 'Save first, and check before repeating anything.', src: failure },
  ] },
  { id: 'ai', name: 'AI and its cost', title: 'The right model, at a small price', line: 'We tested the models on our own messages before we chose.', figures: [
    { title: 'AI benchmark', line: 'Accuracy, speed and cost, side by side.', src: benchmark },
    { title: 'AI cost', line: 'About Tk 0.13 for one case, and how we keep it there.', src: aiCost },
    { title: 'LLM cost comparison', line: 'The models we use, and the one we left out.', src: llmCost },
  ] },
  { id: 'business', name: 'Business', title: 'Who pays, and why us', line: 'Banks and wallets pay. Victims never do.', figures: [
    { title: 'Business model', line: 'A fixed monthly fee, so we earn nothing from a freeze itself.', src: business },
    { title: 'Why we are better', line: 'What exists in Bangladesh today, next to Golden Hour.', src: existing },
  ] },
]
const all = parts.flatMap((p) => p.figures)

/** Fades its content in when it first comes into view. */
function Reveal({ children, className = '' }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [seen, setSeen] = useState(false)
  useEffect(() => {
    const watch = new IntersectionObserver(([e]) => { if (e.isIntersecting) { setSeen(true); watch.disconnect() } }, { rootMargin: '0px 0px -8% 0px' })
    watch.observe(ref.current!)
    return () => watch.disconnect()
  }, [])
  return <div ref={ref} className={`reveal ${seen ? 'seen ' : ''}${className}`}>{children}</div>
}

const steps: [string, string][] = [
  ['Read the message', 'Rahima writes in Banglish: "amar 85 hajar taka niye geche!" AI turns it into facts.'],
  ['Find the payment', 'Her bank records show it: 85,000 Tk went to an account at Neon Bank.'],
  ['Follow the money', 'It was split. 45,000 Tk went to Doel Wallet and 39,950 Tk to Old Harbour Bank. 10,000 Tk is already cash.'],
  ['Judge each account', 'Code looks for signs, such as a new account or money that rushes out.'],
  ['Check the bank\'s rule', 'Each bank wants different proof. We read its own document and prepare exactly that.'],
  ['Freeze the stolen part', '74,950 Tk is held, 88% of the loss. Only the stolen amount is touched.'],
]

function Tracing() {
  const [at, setAt] = useState(0)
  const [playing, setPlaying] = useState(() => !matchMedia('(prefers-reduced-motion: reduce)').matches)
  useEffect(() => {
    if (!playing) return
    const timer = setTimeout(() => setAt((at + 1) % steps.length), at === steps.length - 1 ? 5000 : 3200)
    return () => clearTimeout(timer)
  }, [at, playing])

  // on a phone the scene is wider than the screen: follow the money to the right
  const scene = useRef<HTMLDivElement>(null)
  useEffect(() => { scene.current!.scrollTo({ left: at < 2 ? 0 : 9999, behavior: 'smooth' }) }, [at])

  const on = (from: number) => (at >= from ? 'on' : '')
  const way = (from: number, d: string, label: string, x: number, y: number) => (
    <g className={`way ${on(from)}`}>
      <path d={d} pathLength="1" />
      {at >= from && at < 5 && <circle r="6"><animateMotion dur="1.6s" repeatCount="indefinite" path={d} /></circle>}
      <text x={x} y={y}>{label}</text>
    </g>
  )
  const place = (from: number, x: number, y: number, name: string, bank: string, left: string, suspect = true) => (
    <g className={`place ${on(from)} ${suspect && at === 3 ? 'judged' : ''} ${suspect && at === 4 ? 'ruled' : ''} ${suspect && at === 5 ? 'frozen' : ''}`} transform={`translate(${x} ${y})`}>
      <rect x="-88" y="-42" width="176" height="84" rx="12" />
      <text className="name" y="-14">{name}</text><text y="6">{bank}</text><text className="sum" y="28">{suspect && at === 5 ? `${left} frozen` : left}</text>
    </g>
  )
  return (
    <div className="tracing">
      <div className="scene" ref={scene}>
        <svg viewBox="0 0 1040 400" role="img" aria-label="Rahima's 85,000 Tk goes to Neon Bank, then to Doel Wallet and Old Harbour Bank. 74,950 Tk is frozen and 10,000 Tk was taken out as cash.">
          {way(1, 'M192 200H312', '85,000', 252, 188)}
          {way(2, 'M488 180C560 170 560 100 632 95', '45,000', 548, 112)}
          {way(2, 'M488 220C560 230 560 300 632 305', '39,950', 548, 304)}
          {way(2, 'M808 95H878', '10,000', 843, 83)}
          {place(0, 102, 200, 'Rahima', 'Byte City Bank', at ? '-85,000 Tk' : '"taka niye geche!"', false)}
          {place(1, 400, 200, 'Account 1', 'Neon Bank', at > 1 ? '50 Tk left' : '85,000 Tk', false)}
          {place(2, 720, 95, 'Account 2', 'Doel Wallet', '35,000 Tk')}
          {place(2, 720, 305, 'Account 3', 'Old Harbour Bank', '39,950 Tk')}
          <g className={`place cash ${on(2)}`} transform="translate(955 95)"><rect x="-76" y="-32" width="152" height="64" rx="12" /><text className="name" y="-4">Cash machine</text><text y="17">10,000 Tk gone</text></g>
        </svg>
      </div>
      <ol>
        {steps.map(([name], i) => <li key={name}><button type="button" aria-pressed={i === at} className={i < at ? 'done' : ''} onClick={() => { setAt(i); setPlaying(false) }}><b>{i + 1}</b>{name}</button></li>)}
      </ol>
      <div className="say">
        <p key={at}>{steps[at][1]}</p>
        <button type="button" className="quiet" onClick={() => setPlaying(!playing)}>{playing ? 'Pause' : 'Play'}</button>
      </div>
      <small>An invented example. It shows no real customer.</small>
    </div>
  )
}

const measures = {
  Cost: { title: 'Cost of reading 1,000 messages', max: 590, rows: [['Meta Spark', 590, 'about Tk 590'], ['Meta Muse Ember', 34, 'about Tk 34'], ['Claude Haiku', 14, 'about Tk 14'], ['OpenAI Luna', 24, 'about Tk 24']] },
  Speed: { title: 'Typical time for one message', max: 9.5, rows: [['Meta Spark', 9.5, '9 to 10 s'], ['Meta Muse Ember', 2.3, '2.3 s'], ['Claude Haiku', 1.2, '1.2 s'], ['OpenAI Luna', 1.6, '1.6 s']] },
  Accuracy: { title: 'Read fully right, out of 18 hard messages', max: 18, rows: [['Meta Spark', 18, '18'], ['Meta Muse Ember', 17, '17'], ['Claude Haiku', 15, '15'], ['OpenAI Luna', 0, 'not in this test (107 of 120 in another)']] },
} satisfies Record<string, { title: string; max: number; rows: [string, number, string][] }>
const roles = ['Not used', '1st choice', '2nd, backup', '3rd, optional']

function Bench() {
  const [by, setBy] = useState<keyof typeof measures>('Cost')
  const { title, max, rows } = measures[by]
  return (
    <div className="bench">
      <div className="benchhead">
        <h3>{title}</h3>
        <div className="picks" role="group" aria-label="What to compare">{(Object.keys(measures) as (keyof typeof measures)[]).map((k) => <button key={k} type="button" aria-pressed={k === by} onClick={() => setBy(k)}>{k}</button>)}</div>
      </div>
      <dl>
        {rows.map(([model, n, label], i) => (
          <div key={model} className={`m${i}`}><dt>{model}<small>{roles[i]}</small></dt><dd><i style={{ width: `${(n / max) * 68}%` }} /><span>{label}</span></dd></div>
        ))}
      </dl>
      <small>Our own tests on 1 January 2027. Spark's cost and time come from 18 messages, the others' from 120. Tk 125 = $1.</small>
    </div>
  )
}

function Viewer({ at, go, onClose }: { at: number; go: (to: number) => void; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  const [zoom, setZoom] = useState(false)
  useEffect(() => { ref.current?.showModal() }, [])
  const move = (by: number) => { setZoom(false); go((at + by + all.length) % all.length) }
  const f = all[at]
  return (
    <dialog ref={ref} className="viewer" aria-label={f.title} onClose={onClose}
      onKeyDown={(e) => { if (!zoom && e.key === 'ArrowRight') move(1); if (!zoom && e.key === 'ArrowLeft') move(-1) }}>
      <header>
        <strong>{f.title}</strong><span>{at + 1} of {all.length}</span>
        <button type="button" className="light" onClick={() => setZoom(!zoom)} aria-pressed={zoom}>{zoom ? 'Fit' : 'Zoom in'}</button>
        <button type="button" className="light" onClick={() => move(-1)} aria-label="Previous diagram"><Icon name="back" /></button>
        <button type="button" className="light" onClick={() => move(1)} aria-label="Next diagram"><Icon name="next" /></button>
        <button type="button" className="light" onClick={() => ref.current?.close()} aria-label="Close"><Icon name="close" /></button>
      </header>
      <div className={zoom ? 'stage zoomed' : 'stage'} tabIndex={zoom ? 0 : undefined}><img key={f.src} src={f.src} alt={`${f.title}. ${f.line}`} onClick={() => setZoom(!zoom)} /></div>
    </dialog>
  )
}

export function Know() {
  const [here, setHere] = useState(parts[0].id)
  const [open, setOpen] = useState<number | null>(null)
  useEffect(() => {
    const before = document.title
    document.title = 'Know more - Golden Hour'
    const watch = new IntersectionObserver((seen) => seen.forEach((e) => { if (e.isIntersecting) setHere(e.target.id) }), { rootMargin: '-25% 0px -70% 0px' })
    parts.forEach((p) => watch.observe(document.getElementById(p.id)!))
    return () => { watch.disconnect(); document.title = before }
  }, [])
  const jump = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })

  return (
    <div className="know">
      <header className="cover">
        <Network />
        <div className="coverbar"><a className="brand" href="#/"><Logo /><span>Golden Hour</span></a><a className="button light" href="#/"><Icon name="back" />Back</a></div>
        <div className="covertext">
          <h1>See how stolen money gets stopped</h1>
          <p>The design, the decisions, the tests and the costs behind Golden Hour.</p>
          <button type="button" className="go-in" onClick={() => jump('how')}>Follow a theft<Icon name="next" /></button>
        </div>
        <dl>
          <div><dt>First action after a message</dt><dd>2 to 7 s</dd></div>
          <div><dt>AI cost of one case</dt><dd>Tk 0.13</dd></div>
          <div><dt>AI companies, so one can fail</dt><dd>3</dd></div>
          <div><dt>Wallet theft recovered in Bangladesh, 2025</dt><dd>8.7%</dd></div>
        </dl>
      </header>
      <nav className="partnav" aria-label="Parts of this page">
        {parts.map((p) => <button key={p.id} type="button" aria-current={here === p.id ? 'true' : undefined} onClick={() => jump(p.id)}>{p.name}</button>)}
      </nav>
      <main>
        {parts.map((p) => (
          <section key={p.id} id={p.id}>
            <Reveal className="parthead"><h2>{p.title}</h2><p>{p.line}</p></Reveal>
            {p.id === 'how' && <Reveal><Tracing /></Reveal>}
            {p.id === 'ai' && <Reveal><Bench /></Reveal>}
            {p.figures.map((f) => {
              const show = () => setOpen(all.indexOf(f))
              const [w, h] = f.wide ?? [1920, 1080]
              return (
                <Reveal key={f.title} className="figure">
                  <div className="figurehead"><div><h3>{f.title}</h3><p>{f.line}</p></div><button type="button" className="quiet" onClick={show} aria-label={`Open ${f.title} in full size`}><Icon name="eye" />Full size</button></div>
                  <button type="button" className="sheetimg" onClick={show} tabIndex={-1} aria-hidden="true"><img src={f.src} width={w} height={h} alt="" /></button>
                </Reveal>
              )
            })}
          </section>
        ))}
        <p className="end"><a className="button" href="#/">Back to sign in</a></p>
      </main>
      {open !== null && <Viewer at={open} go={setOpen} onClose={() => setOpen(null)} />}
    </div>
  )
}
