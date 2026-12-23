# Email

Email is off until you set it up. With it on, people can reset their own
password, and get invites, security notices and a weekly report.

- [Set it up](#set-it-up)
- [Loops](#loops)
- [What it sends](#what-it-sends)
- [Bounces](#bounces)
- [Stay within a free plan](#stay-within-a-free-plan)
- [Send reports from another address](#send-reports-from-another-address)

## Set it up

1. **Choose a mail service** and add its values to your
   [settings](settings.md), with the address people open:

   ```bash
   TIMECODIN_PUBLIC_URL=https://time.example.com
   TIMECODIN_SMTP=smtps://resend:API_KEY@smtp.resend.com:465
   TIMECODIN_MAIL_FROM=timecodin@example.com
   ```

2. **Prove the domain is yours.** Add the SPF and DKIM records the service shows
   you to your DNS, and a DMARC record such as `_dmarc  TXT  "v=DMARC1; p=none"`.
   Without them, Gmail and Yahoo put your mail in spam or refuse it.
3. **Restart TimeCodin,** then add your own email on your account page. You
   should get a link to confirm it.

| Service | `TIMECODIN_SMTP` | Free plan (check theirs) |
| --- | --- | --- |
| Resend | `smtps://resend:API_KEY@smtp.resend.com:465` | 100 a day |
| Brevo | `smtp://LOGIN:SMTP_KEY@smtp-relay.brevo.com:587` | 300 a day |
| Amazon SES | `smtp://SMTP_USER:SMTP_PASSWORD@email-smtp.REGION.amazonaws.com:587` | none; about $0.10 per 1,000 |
| Postmark | `smtp://SERVER_TOKEN:SERVER_TOKEN@smtp.postmarkapp.com:587` | 100 a month |
| Mailgun | `smtp://postmaster%40mg.example.com:PASSWORD@smtp.mailgun.org:587` | 100 a day |
| Gmail | `smtps://you%40gmail.com:APP_PASSWORD@smtp.gmail.com:465` | for a small server of your own |
| [Loops](#loops) | the line `timecodin loops` prints | see theirs |
| Postfix on the same machine | `smtp://localhost:25` | |
| [Mailpit](https://mailpit.axllent.org), for testing | `smtp://localhost:1025` | shows emails in a web page and sends nothing |

- Write `@` in a user name as `%40`, and other special characters in a password
  the same way, such as `%2F` for `/`.
- `smtp://` uses STARTTLS and `smtps://` uses TLS from the start. One of them is
  required, except to a mail server on the same machine.

## Loops

[Loops](https://loops.so) keeps the design of each email on its own site, so it
needs two templates before it can send. Verify your sending domain there, make an
API key under **Settings → API**, and run:

```bash
timecodin loops -test you@example.com
```

It asks for the key, publishes the templates, sends you a test email, and prints
the `TIMECODIN_SMTP` line to use. You don't need `TIMECODIN_MAIL_FROM`: emails
come from `hello@` your sending domain, or the name you give with `-from`.

You can change the design on Loops, as long as the variables stay. Running the
command again leaves your design alone. `-reset` puts TimeCodin's back.

Two things work less well than with a mail server:

- Loops shows most bounces only on its own site, so TimeCodin keeps sending to
  those addresses.
- Weekly reports have a link that stops them, but not the Unsubscribe button that
  mail apps show.

## What it sends

| Email | When |
| --- | --- |
| Confirm your address | Someone adds an email on their account page. It counts once they open the link |
| Password reset | Someone uses **Forgot your password?** The link works once, for 30 minutes |
| Invite | An admin invites someone by email. The link works for one person |
| Security notice | A password, 2FA, passkey, sign-in method, key, forwarding or email changes, or a computer is allowed |
| Weekly report | Monday morning in each person's time zone, with last week's time, top projects and goals |

- One email belongs to one account, and is used only for these emails.
- A new password signs the account out everywhere. 2FA, when on, is still asked
  for.
- Security notices say when it happened, from which address, and what to do if it
  wasn't you. When the email itself changes, the old address is told.
- Reports are on by default and skipped after a week with no coding. People can
  stop them on their account page, by the link in each report, or with the
  Unsubscribe button in their mail app.

Emails wait in the database and are sent in the background. If the mail server is
down, TimeCodin tries for about 18 hours. Once an email is sent, its text is
deleted, since it holds the link. Links carry their code after `#`, so it never
reaches a server log.

## Bounces

When a mail server refuses an address for good, such as "no such user", TimeCodin
stops sending to it. The person sees why on their account page. **Try again**
there, or confirming the address again, clears it.

## Stay within a free plan

```bash
TIMECODIN_MAIL_DAILY_LIMIT=100
```

This counts all mail over any 24 hours. Account emails go first, and reports keep
a tenth of the limit free for them. Reports that don't fit wait for room, and are
dropped after three days. The log says so when the limit holds mail back.

## Send reports from another address

Reports are most of the mail a busy server sends. To keep complaints about them
from hurting password resets, send them from a subdomain with its own SPF and
DKIM records:

```bash
TIMECODIN_MAIL_FROM_REPORTS=reports@updates.example.com
```

`TIMECODIN_SMTP_REPORTS` sends them through another service as well.
