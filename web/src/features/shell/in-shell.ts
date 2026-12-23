import { createContext } from 'react'

/** True inside the signed-in app, which has its own top bar and main landmark. */
export const InShell = createContext(false)
