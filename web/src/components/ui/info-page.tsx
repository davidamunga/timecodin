import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { Wordmark } from '../logo'
import { SiteNav } from '../site-nav'
import { SourceNote } from '../source-note'

/** A page to read, for anyone: signed in or not. */
export function InfoPage({ title, intro, children }: { title: string; intro: ReactNode; children: ReactNode }) {
  return (
    <>
      <SiteNav />
      <main className="stage public">
        <div className="page info">
          <header className="public-head">
            <Link to="/" className="wordmark" aria-label="TimeCodin">
              <Wordmark />
            </Link>
            <h1>{title}</h1>
            <p className="lede">{intro}</p>
          </header>
          {children}
        </div>
      </main>
      <SourceNote />
    </>
  )
}
