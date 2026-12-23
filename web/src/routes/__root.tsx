import textFont from '@fontsource-variable/hanken-grotesk/files/hanken-grotesk-latin-wght-normal.woff2?url'
import monoFont from '@fontsource-variable/martian-mono/files/martian-mono-latin-wght-normal.woff2?url'
import { HotkeysProvider } from '@tanstack/react-hotkeys'
import { QueryClientProvider } from '@tanstack/react-query'
import { createRootRoute, HeadContent, Outlet, Scripts } from '@tanstack/react-router'
import { type ReactNode, useLayoutEffect } from 'react'
import { AskDialog } from '../components/ask-dialog'
import { ConfirmGate } from '../components/confirm-gate'
import { Crashed } from '../components/dead-end'
import { queryClient } from '../lib/query'
import { applyTheme, BAR_COLOR, ui } from '../lib/store'
import appCss from '../styles.css?url'

// Applied before first paint so a dark-theme user never sees a paper flash.
const themeBoot = `try{var r=document.documentElement,t=localStorage.getItem('timecodin.theme');if(t==='light'||t==='dark')r.setAttribute('data-theme',t);var d=t==='dark'||(t!=='light'&&matchMedia('(prefers-color-scheme: dark)').matches);if(d)r.classList.add('dark')}catch(e){}`

export const Route = createRootRoute({
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
      { name: 'color-scheme', content: 'light dark' },
      { title: 'TimeCodin' },
    ],
    links: [
      // Asked for with the page, not once the first text needs them.
      ...[textFont, monoFont].map((href) => ({
        rel: 'preload',
        as: 'font',
        type: 'font/woff2',
        crossOrigin: 'anonymous' as const,
        href,
      })),
      { rel: 'stylesheet', href: appCss },
      { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
      { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      { rel: 'manifest', href: '/manifest.json' },
    ],
  }),
  component: RootComponent,
  // This replaces the whole document, so it brings its own.
  errorComponent: ({ error }) => (
    <RootDocument>
      <Crashed error={error} />
    </RootDocument>
  ),
})

function RootComponent() {
  return (
    <RootDocument>
      <QueryClientProvider client={queryClient}>
        {/* UI SDK's command list handles its own arrow keys; let it. */}
        <HotkeysProvider defaultOptions={{ hotkey: { ignoreDefaultPrevented: true } }}>
          <Outlet />
          <ConfirmGate />
          <AskDialog />
        </HotkeysProvider>
      </QueryClientProvider>
    </RootDocument>
  )
}

function RootDocument({ children }: Readonly<{ children: ReactNode }>) {
  // React builds a new document when it can't take over the one it was sent, or
  // after a crash. That one lacks what the theme script set.
  useLayoutEffect(() => applyTheme(ui.state.theme), [])
  return (
    // The theme script may set data-theme before hydration; that is intended.
    <html lang="en" suppressHydrationWarning>
      <head>
        {/* biome-ignore lint/security/noDangerouslySetInnerHtml: a constant in this file; it must run before first paint */}
        <script dangerouslySetInnerHTML={{ __html: themeBoot }} />
        <HeadContent />
        {/* Here, as the router keeps only one tag of each name. */}
        <meta name="theme-color" media="(prefers-color-scheme: light)" content={BAR_COLOR.light} />
        <meta name="theme-color" media="(prefers-color-scheme: dark)" content={BAR_COLOR.dark} />
      </head>
      <body>
        {children}
        <Scripts />
      </body>
    </html>
  )
}
