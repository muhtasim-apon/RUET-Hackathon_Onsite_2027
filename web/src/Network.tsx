import { useEffect, useRef } from 'react'
import { banks } from './words'

// Five banks with accounts around them. Stolen money hops from account to account,
// our trace follows it, and the payment is frozen when the trace or the pointer reaches it.
// It is a drawing of the idea: it shows no real cases.

type Point = { x: number; y: number }
type Theft = { way: number[]; at: number; trace: number; held: number }

const hubs: [string, number, number][] = [['BCB', .2, .27], ['DOEL', .55, .17], ['NEON', .83, .36], ['OHB', .33, .54], ['SKY', .68, .6]]
const roads = [[0, 1], [1, 2], [0, 3], [1, 3], [1, 4], [2, 4], [3, 4]]
const AROUND = 7
const red = '#ff5a76', gold = '#f5bd4f', green = '#4fd6a0'
const random = (n: number) => Math.floor(Math.random() * n)

/** A way through three banks: account, bank, bank, account, bank, bank, account. Hubs are 0 to 4, accounts follow. */
function theft(): Theft {
  const account = (hub: number) => hubs.length + hub * AROUND + random(AROUND)
  const next = (hub: number, not = -1) => {
    const ways = roads.filter((r) => r.includes(hub)).map((r) => (r[0] === hub ? r[1] : r[0])).filter((h) => h !== not)
    return ways[random(ways.length)]
  }
  const a = random(hubs.length), b = next(a), c = next(b, a)
  return { way: [account(a), a, b, account(b), b, c, account(c)], at: 0, trace: -1.6, held: 0 }
}

export function Network() {
  const ref = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    const canvas = ref.current!
    const g = canvas.getContext('2d')!
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches
    const pointer = { x: -999, y: -999 }
    let w = 0, h = 0, frame = 0, last = 0
    let thefts = [theft()]

    const size = () => {
      const box = canvas.getBoundingClientRect(), ratio = Math.min(devicePixelRatio, 2)
      w = box.width; h = box.height
      canvas.width = w * ratio; canvas.height = h * ratio
      g.setTransform(ratio, 0, 0, ratio, 0, 0)
      if (still) draw(0)
    }
    const near = (p: Point, far: number) => Math.max(0, 1 - Math.hypot(p.x - pointer.x, p.y - pointer.y) / far)

    /** Where every point is now: accounts circle slowly, and everything leans a little towards the pointer. */
    function places(time: number): Point[] {
      const low = h < 300 // the drawing has its own strip on a phone
      const r = Math.min(w, h) * (low ? .14 : .105)
      const hub = hubs.map(([, x, y]) => ({ x: x * w, y: y * h * (low ? 1.2 : 1) }))
      const all = [...hub, ...hub.flatMap((c, i) => Array.from({ length: AROUND }, (_, k) => {
        const turn = (k / AROUND) * Math.PI * 2 + i + time / 26000, out = r * (1 + .28 * Math.sin(k * 2.3 + i))
        return { x: c.x + Math.cos(turn) * out, y: c.y + Math.sin(turn) * out }
      }))]
      return all.map((p) => { const pull = near(p, 190) * .1; return { x: p.x + (pointer.x - p.x) * pull, y: p.y + (pointer.y - p.y) * pull } })
    }
    const along = (way: number[], at: number, p: Point[]): Point => {
      const i = Math.min(Math.max(Math.floor(at), 0), way.length - 2), t = Math.min(Math.max(at - i, 0), 1)
      const a = p[way[i]], b = p[way[i + 1]]
      return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t }
    }
    const line = (a: Point, b: Point) => { g.beginPath(); g.moveTo(a.x, a.y); g.lineTo(b.x, b.y); g.stroke() }
    const disc = (p: Point, r: number, fill: string) => { g.fillStyle = fill; g.beginPath(); g.arc(p.x, p.y, r, 0, 7); g.fill() }

    function draw(time: number) {
      const step = Math.min(time - last, 50) / 1000
      last = time
      g.clearRect(0, 0, w, h)
      const p = places(time)
      g.lineWidth = 1
      for (const [a, b] of roads) { g.strokeStyle = 'rgba(206,190,240,.42)'; line(p[a], p[b]) }
      for (let i = hubs.length; i < p.length; i++) {
        const hub = p[Math.floor((i - hubs.length) / AROUND)], lit = near(p[i], 150)
        g.strokeStyle = `rgba(206,190,240,${.24 + lit * .5})`; line(hub, p[i])
        disc(p[i], 2.6 + lit * 2, `rgba(226,216,250,${.5 + lit * .5})`)
      }

      g.textAlign = 'center'
      hubs.forEach(([bank], i) => {
        const lit = near(p[i], 170)
        disc(p[i], 15 + lit * 3, '#2b2058')
        g.strokeStyle = `rgba(240,232,255,${.55 + lit * .45})`; g.lineWidth = 1.500
        g.beginPath(); g.arc(p[i].x, p[i].y, 15 + lit * 3, 0, 7); g.stroke()
        // the sign of a bank: a roof on three columns
        g.beginPath()
        g.moveTo(p[i].x - 7, p[i].y - 2); g.lineTo(p[i].x, p[i].y - 7); g.lineTo(p[i].x + 7, p[i].y - 2)
        for (const x of [-5, 0, 5]) { g.moveTo(p[i].x + x, p[i].y); g.lineTo(p[i].x + x, p[i].y + 5) }
        g.moveTo(p[i].x - 7, p[i].y + 7); g.lineTo(p[i].x + 7, p[i].y + 7); g.stroke()
        g.font = '500 12px "IBM Plex Sans", sans-serif'; g.fillStyle = 'rgba(240,235,255,.85)'
        g.fillText(banks[bank], p[i].x, p[i].y + 34)
      })

      for (const t of thefts) {
        const money = along(t.way, t.at, p)
        if (!t.held && !still) {
          t.at = Math.min(t.at + step * .8, t.way.length - 1)
          t.trace += step * (t.at >= t.way.length - 1 ? 1.6 : 1)
          if (t.at > .3 && (t.trace >= t.at || near(money, 46))) t.held = time
        }
        // the way the trace has walked, then the money itself
        g.strokeStyle = t.held ? green : gold; g.lineWidth = 2
        g.globalAlpha = t.held ? Math.max(0, 1 - (time - t.held) / 2600) : .9
        const walked = t.held ? t.at : t.trace
        for (let i = 0; i < walked; i++) line(p[t.way[i]], along(t.way, Math.min(walked, i + 1), p))
        if (!t.held && t.trace > 0) disc(along(t.way, t.trace, p), 4, gold)
        if (t.held) {
          const age = (time - t.held) / 1000, ring = 12 + 10 * Math.exp(-age * 5)
          disc(money, 6, green)
          g.beginPath(); g.arc(money.x, money.y, ring, 0, 7); g.stroke()
          g.font = '600 13px "IBM Plex Sans", sans-serif'; g.fillStyle = green; g.fillText('Frozen', money.x, money.y - 22)
        } else {
          disc(money, 11 + Math.sin(time / 160) * 2, 'rgba(255,90,118,.25)'); disc(money, 5.500, red)
        }
        g.globalAlpha = 1
      }

      thefts = thefts.filter((t) => !t.held || time - t.held < 2600)
      if (thefts.length < 3 && Math.random() < step * .9) thefts.push(theft())
      if (!still) frame = requestAnimationFrame(draw)
    }

    const move = (e: PointerEvent) => { const box = canvas.getBoundingClientRect(); pointer.x = e.clientX - box.left; pointer.y = e.clientY - box.top }
    const leave = () => { pointer.x = pointer.y = -999 }
    const area = canvas.parentElement!
    const watch = new ResizeObserver(size)
    if (still) thefts = [{ ...theft(), at: 4.500, trace: 3.200 }]
    watch.observe(canvas)
    if (!still) {
      area.addEventListener('pointermove', move)
      area.addEventListener('pointerleave', leave)
      frame = requestAnimationFrame(draw)
    }
    return () => { cancelAnimationFrame(frame); watch.disconnect(); area.removeEventListener('pointermove', move); area.removeEventListener('pointerleave', leave) }
  }, [])
  return <canvas ref={ref} className="network" aria-hidden="true" />
}
