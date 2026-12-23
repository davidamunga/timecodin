import { createFileRoute, Link } from '@tanstack/react-router'
import { SectionHead } from '../components/masthead'
import { StartFree } from '../components/start-free'
import { InfoPage } from '../components/ui/info-page'
import { useTitle } from '../hooks/use-title'
import { CONTRIBUTORS, REPO } from '../lib/project'

export const Route = createFileRoute('/about')({ component: About })

function About() {
  useTitle('About')
  return (
    <InfoPage title="About TimeCodin" intro="Time tracking for Developers and Agents">
      <section className="section">
        <SectionHead title="What it is" />
        <p>
          TimeCodin notes which project and language you work in while you code, and shows where the time went: by day,
          by project, alone or with a team. There is no timer to start. It counts time with AI coding agents too.
        </p>
        <p>
          Your code never leaves your computer, and nothing about you is public until you turn it on. TimeCodin is free
          and open source: use it on <a href="https://timecodin.com">timecodin.com</a>, or{' '}
          <a href={`${REPO}#start`} target="_blank" rel="noreferrer">
            run your own
          </a>
          .
        </p>
      </section>

      <section className="section">
        <SectionHead title="Who makes it" />
        <ul className="people">
          {CONTRIBUTORS.map((c) => (
            <li key={c.url}>
              <a href={c.url} target="_blank" rel="noopener">
                {c.name}
              </a>
              <span className="muted">{c.did}</span>
            </li>
          ))}
        </ul>
        <p>
          You can help too.{' '}
          <a href={`${REPO}/blob/main/CONTRIBUTING.md`} target="_blank" rel="noreferrer">
            Read how to contribute
          </a>
          , and add your name here with your first change.
        </p>
      </section>

      <section className="section">
        <SectionHead title="Get in touch" />
        <p>
          Something unclear? Start with <Link to="/help">Help</Link>. Found a mistake or have an idea?{' '}
          <a href={`${REPO}/issues`} target="_blank" rel="noreferrer">
            Open an issue on GitHub
          </a>
          .
        </p>
      </section>
      <StartFree title="See where your week goes" about="One command sets it up, in the editor you already use." />
    </InfoPage>
  )
}
