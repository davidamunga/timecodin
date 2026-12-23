import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { RouterButton } from '@/components/ui/router-button'
import { Masthead, SectionHead } from '../components/masthead'
import { AboutYou } from '../features/account/about-you'
import { AccountActivity } from '../features/account/activity'
import { ApiKey } from '../features/account/api-key'
import { Computers } from '../features/account/computers'
import { DeleteAccount } from '../features/account/delete-account'
import { DigestSettings } from '../features/account/digest'
import { EmailSetting, WeeklyReport } from '../features/account/email'
import { Forwarding } from '../features/account/forwarding'
import { GoalSettings } from '../features/account/goals'
import { ManualTime } from '../features/account/manual-time'
import { Passkeys } from '../features/account/passkeys'
import { ChangePassword } from '../features/account/password'
import { PublicProfile } from '../features/account/public-profile'
import { ReadOnlyTokens } from '../features/account/read-only-tokens'
import { ProjectRules } from '../features/account/rules'
import { Sessions } from '../features/account/sessions'
import { SignInMethods } from '../features/account/sign-in-methods'
import { TwoFactor } from '../features/account/two-factor'
import { YourData } from '../features/account/your-data'
import { accountQuery, meQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/account')({
  // Set by the server on the way back from connecting a sign-in method.
  validateSearch: (s: Record<string, unknown>): { linked?: string; link_error?: string } => ({
    linked: typeof s.linked === 'string' ? s.linked : undefined,
    link_error: typeof s.link_error === 'string' ? s.link_error : undefined,
  }),
  component: Account,
})

function Account() {
  const { data: me } = useSuspenseQuery(meQuery)
  const { org } = Route.useParams()
  const { linked, link_error } = Route.useSearch()
  const { data: account } = useQuery(accountQuery)
  const hasPassword = account?.has_password ?? true

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: 'Account' }]}
        title="Account"
        actions={
          me.admin && (
            <RouterButton to="/o/$org/admin" params={{ org }} variant="secondary" size="small">
              Server page
            </RouterButton>
          )
        }
      >
        Signed in as <b>{me.username}</b>.{me.admin && ' You run this server.'}
      </Masthead>

      <Part title="Profile">
        <AboutYou me={me} />
        <PublicProfile username={me.username} />
      </Part>
      <Part title="Editor connection">
        <Computers />
        <ApiKey hasPassword={hasPassword} />
        <ReadOnlyTokens />
      </Part>
      <Part title="Goals and streak">
        <GoalSettings />
      </Part>
      <Part title="Projects and rules">
        <ProjectRules />
      </Part>
      <Part title="Manual time">
        <ManualTime />
      </Part>
      <Part title="Weekly digest">
        <DigestSettings />
      </Part>
      <Part title="Send time to another server">
        <Forwarding />
      </Part>
      <Part title="Your data">
        <YourData />
      </Part>
      <Part title="Security">
        {account && (account.can_email || account.email.email || account.email.pending) && (
          <EmailSetting email={account.email} canEmail={account.can_email} bounced={account.bounced} />
        )}
        {account?.can_email && account.email.email && <WeeklyReport on={account.weekly_report} />}
        <ChangePassword hasPassword={hasPassword} />
        <TwoFactor hasPassword={hasPassword} />
        <Passkeys />
        <SignInMethods linked={linked} failed={link_error} />
        <Sessions />
        <AccountActivity />
      </Part>

      <DeleteAccount username={me.username} hasPassword={hasPassword} />
    </div>
  )
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="section">
      <SectionHead title={title} />
      {children}
    </section>
  )
}
