export type Question = {
  title: string
  about?: string
  /** What the button that goes ahead says, such as "Delete group". */
  yes: string
  /** Takes something away, so its button is red. */
  danger?: boolean
}

let show: ((q: Question) => Promise<boolean>) | null = null

/** Set by <AskDialog/>. */
export function setAskHandler(fn: typeof show) {
  show = fn
}

/** Asks before something that is hard to undo. True when they go ahead. */
export const ask = (q: Question) => (show ? show(q) : Promise.resolve(false))
