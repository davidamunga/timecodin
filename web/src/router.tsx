import { createRouter } from '@tanstack/react-router'
import { Crashed, NotFound } from './components/dead-end'
import { routeTree } from './routeTree.gen'

// Made-up data for checking the pages, with ?data=worst. Never in a build.
if (import.meta.env.DEV && typeof window !== 'undefined') await import('./dev/sample-switch')

export function getRouter() {
  return createRouter({
    routeTree,
    scrollRestoration: true,
    defaultPendingComponent: () => <div className="boot" aria-busy="true" />,
    defaultNotFoundComponent: NotFound,
    defaultErrorComponent: Crashed,
  })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
