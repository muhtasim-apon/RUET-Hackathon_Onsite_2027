// Plain words for what the service stores.

export const taka = (n: number) => n.toLocaleString('en-US') + ' Tk'
export const usd = (n: number) => '$' + n.toFixed(n < 0.1 ? 4 : 2)

const clock = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Dhaka', hour: '2-digit', minute: '2-digit' })
const day = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Dhaka', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
export const time = (at: string | null) => (at ? clock.format(new Date(at)) : '')
const isoDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Dhaka' })
/** The day in Dhaka as 2027-01-01, to compare with a date field. */
export const dayOf = (at: string | null) => (at ? isoDay.format(new Date(at)) : '')
export const date = (at: string | null) => (at ? day.format(new Date(at)) : '')

export const banks: Record<string, string> = {
  BCB: 'Byte City Bank', DOEL: 'Doel Wallet', NEON: 'Neon Bank', OHB: 'Old Harbour Bank', SKY: 'Skyline Bank', CASH: 'Cash', CITY: 'City Banking Office',
}
export const bankName = (id: string) => banks[id] ?? id

const words: Record<string, string> = {
  INVESTIGATING: 'Looking into it', WAITING: 'Waiting', ACTING: 'Acting now', CLOSING: 'Closing', CLOSED: 'Closed',
  RECOVERED: 'All money held', PARTIAL: 'Part of the money held', LOST: 'Money could not be saved', REJECTED: 'No action needed',
  DUPLICATE: 'Already reported', RELEASED: 'Freeze lifted', RELEASE_REFUSED: 'Freeze stays',
  MONEY_STOLEN: 'Stolen money', SENT_BY_MISTAKE: 'Sent by mistake', PURCHASE_DISPUTE: 'Purchase dispute', RELEASE_REQUEST: 'Wants a freeze lifted',
  ACCOUNT_INFO: 'Asks about an account', QUESTION: 'Question', UNCLEAR: 'Unclear message', WITHDRAWN: 'Report taken back',
  SUPPORTED: 'Well supported', SUSPECTED: 'Suspected', UNSUPPORTED: 'Not supported',
  FREEZE: 'Freeze the money', CONFIRM: 'Make the freeze permanent', RELEASE: 'Lift the freeze', REPLY: 'Answer without a case',
  ACTIVE: 'In force', STARTING: 'Starting', UNDER_REVIEW: 'Must be confirmed again', LAPSED: 'Ended', PERMANENT: 'permanent', TEMPORARY: 'temporary',
  APPROVED: 'Approved', PENDING: 'Waiting for approval', SUSPENDED: 'Suspended', NONE: 'No account yet',
  JOINING: 'Banks joining', RUNNING: 'Running', ENDED: 'Ended', ABANDONED: 'Gone',
}
export const say = (code: string | null) => (code ? words[code] ?? code : '')
