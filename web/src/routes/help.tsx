import { createFileRoute, Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { InstallCommand } from '../components/connect'
import { SectionHead } from '../components/masthead'
import { StartFree } from '../components/start-free'
import { InfoPage } from '../components/ui/info-page'
import { useTitle } from '../hooks/use-title'
import { REPO } from '../lib/project'

export const Route = createFileRoute('/help')({ component: Help })

function Help() {
  useTitle('Help')
  return (
    <InfoPage title="Help" intro="Short answers to what people ask most.">
      <section className="section">
        <SectionHead title="Start" />
        <Question q="How do I connect a computer?">
          <p>Run this on each computer you code on. It opens this site, where you allow the computer.</p>
          <InstallCommand />
        </Question>
        <Question q="My time doesn’t show up">
          <ol>
            <li>Restart your editor, then change a file and save it.</li>
            <li>Look for TimeCodin in the editor’s status bar. If it isn’t there, install the extension again.</li>
            <li>
              In VS Code, run “TimeCodin: Show Log” from the command palette. It says what went wrong. “TimeCodin: Sign
              In” connects the computer again.
            </li>
          </ol>
          <p>Time spent offline isn’t lost. It waits on your computer and is sent later.</p>
        </Question>
        <Question q="Which editors work?">
          <p>
            VS Code, Cursor, Windsurf and VSCodium have TimeCodin’s own extension. For other editors, use their WakaTime
            plugin: set its <code>api_url</code> to <code>{window.location.origin}/api/v1</code> and give it the account
            API key from your Account page.
          </p>
        </Question>
        <Question q="Does it track AI agents?">
          <p>
            Yes, Claude Code and Codex. Run <code>timecodin agent install</code> once. In Codex, then type{' '}
            <code>/hooks</code> and trust TimeCodin’s. Your prompts and code are never sent.
          </p>
        </Question>
      </section>
      <StartFree title="No account yet?" about="It’s free. No card, no timer." />

      <section className="section">
        <SectionHead title="Your time" />
        <Question q="How is time counted?">
          <p>
            Your editor sends a signal when you edit, save or switch files. The time between two signals counts, up to
            15 minutes, so a long break adds 15 minutes at most. A day starts at midnight where you are.
          </p>
        </Question>
        <Question q="Can I bring my time from WakaTime?">
          <p>
            Yes. On your Account page, use “Import from WakaTime”. You can also export everything you have here from the
            same page.
          </p>
        </Question>
      </section>

      <section className="section">
        <SectionHead title="Privacy" />
        <Question q="What does TimeCodin send?">
          <p>
            Times, the project, branch, language, file names within the project, line counts, your editor and the name
            of your computer. Never what is in your files.
          </p>
        </Question>
        <Question q="How do I hide a project’s name?">
          <p>
            Run <code>timecodin private on</code> in its folder. The server then gets a made-up name, and no branch or
            file names. Time sent before keeps the real name.
          </p>
        </Question>
        <Question q="Who can see my time?">
          <p>
            On this site only you, until you share your page, or join the <Link to="/leaderboard/$">leaderboard</Link>,
            a group or an organization.
          </p>
        </Question>
      </section>

      <section className="section">
        <SectionHead title="Your account" />
        <Question q="I forgot my password">
          <p>
            <Link to="/forgot">Ask for a reset link</Link>. This works if you confirmed an email address and the server
            sends email. If not, ask whoever runs the server.
          </p>
        </Question>
        <Question q="How do I remove a computer or delete my account?">
          <p>Both are on your Account page. Deleting your account deletes your time with it, and can’t be undone.</p>
        </Question>
      </section>

      <section className="section">
        <SectionHead title="Still stuck?" />
        <p>
          <a href={`${REPO}/issues/new/choose`} target="_blank" rel="noreferrer">
            Ask on GitHub
          </a>
          . Anyone can read it, so leave out keys and passwords. Report{' '}
          <a href={`${REPO}/security/policy`} target="_blank" rel="noreferrer">
            security problems
          </a>{' '}
          in private. Running your own server? Read the{' '}
          <a href={`${REPO}/blob/main/docs/self-hosting.md`} target="_blank" rel="noreferrer">
            server guide
          </a>
          .
        </p>
      </section>
    </InfoPage>
  )
}

const Question = ({ q, children }: { q: string; children: ReactNode }) => (
  <details className="question">
    <summary>{q}</summary>
    <div>{children}</div>
  </details>
)
