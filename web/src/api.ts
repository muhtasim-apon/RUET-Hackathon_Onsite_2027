import { useCallback, useEffect, useRef, useState } from 'react'

export type User = { id: number; email: string; role: 'ADMIN' | 'OFFICER'; bank: string; bank_name: string; status: string; bank_status: string }

export type CaseRow = {
  id: number; run: string; city_case_id: string | null; state: string; flow: string; matter: string; certainty: string
  urgent: boolean; unsure: boolean; loss: number; frozen: number; cashed_out: number; outcome: string | null
  opened_at: string | null; closed_at: string | null; banks: string[]; cost_usd: number; live: boolean
}

export type Message = { message_id: string; run: string; bank: string; customer: string; body: string; route_reason: string | null; reply: string | null; at: string | null }
export type Step = { kind: string; summary: string; result: string; at: string | null }
export type Decision = {
  id: number; choice: string; certainty: string; reason: string; signals_for: string[] | null; signals_against: string[] | null
  evidence: string[] | null; documents: string[] | null; doubts: string[] | null; rejected_alternative: string; at: string | null; correction: string | null
}
export type Edge = { ref: string; at: string; amount: number; stolen: number; from: string; from_bank: string; to: string; to_bank: string; depth: number }
export type Account = { account_id: string; bank: string; depth: number; arrived: number; remaining: number; involved: boolean; certainty: string; signals_for: string[] | null; signals_against: string[] | null }
export type Freeze = { freeze_id: string; account_id: string; bank: string; amount: number; kind: string; status: string; basis: string | null; ends_at: string | null }

export type CaseDetail = CaseRow & {
  to_caller: string; to_bank: string; messages: Message[] | null; steps: Step[] | null; decisions: Decision[] | null
  edges: Edge[] | null; accounts: Account[] | null; freezes: Freeze[] | null
  links: { case_id: number; account_id: string; reason: string }[] | null
}

export type Notice = { id: number; title: string; body: string; updated_at: string }
export type Doc = { id: string; issuer: string; title: string; effective: string; replaces: string; text: string }

export type Overview = {
  banks: { bank: string; name: string; status: string; connected: boolean; cases: number; open: number; frozen: number }[]
  users: User[]
  runs: { run: string; env: string; status: string; created_at: string; banks: string[]; messages: number; cases: number; loss: number; frozen: number; cost_usd: number }[]
  models: { model: string; purpose: string; calls: number; failed: number; tokens: number; avg_ms: number; cost_usd: number }[]
  failures: { at: string; run: string; what: string; detail: string; state: string }[]
}

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message) }
}

export async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch('/api' + path, {
      method, headers: body === undefined || body instanceof Blob ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined || body instanceof Blob ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'The service does not answer. We keep trying.')
  }
  const data = await response.json().catch(() => null)
  if (!response.ok) throw new ApiError(response.status, data?.error ?? 'Something went wrong.')
  return data as T
}

/** Loads data and loads it again every few seconds. Old data stays on screen meanwhile. Without a path it does nothing. */
export function useLive<T>(path: string | null, seconds = 3) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<ApiError | null>(null)
  const current = useRef(path)
  const load = useCallback(async () => {
    if (!path) return
    try {
      const fresh = await api<T>(path)
      if (current.current === path) { setData(fresh); setError(null) }
    } catch (e) {
      if (current.current === path) setError(e as ApiError)
    }
  }, [path])
  useEffect(() => {
    current.current = path
    setData(null)
    setError(null)
  }, [path])
  useEffect(() => {
    load()
    const timer = setInterval(() => { if (!document.hidden) load() }, seconds * 1000)
    return () => clearInterval(timer)
  }, [load, seconds])
  return { data, error, reload: load }
}
