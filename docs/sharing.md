# Teams and sharing

- [Teams](#teams)
- [Your public page](#your-public-page)
- [Your week as a picture](#your-week-as-a-picture)
- [Leaderboards](#leaderboards)
- [Groups](#groups)
- [Levels and achievements](#levels-and-achievements)

Nothing about you is public until you turn it on, on the **Account** page.

| | Who sees it | What they see |
| --- | --- | --- |
| [Team](#teams) | People in your organization | The team dashboard and ranking |
| [Public page](#your-public-page) | Everyone | Your totals, languages, editors, level and achievements |
| [Leaderboard](#leaderboards) | Everyone | Your name, picture, country, time and languages |
| [Private group](#groups) | Its members | The same as a leaderboard |
| [Public group](#groups) | Everyone signed in | The same as a leaderboard |

## Teams

Everyone has a personal organization. To work with others, create an
organization and send an invite link from **Members**.

Members see the team dashboard and the team's own ranking. You can hide yourself
from that ranking; your time still counts toward the team total. An admin can
hide file names for the whole organization.

## Your public page

<p align="center">
  <img src="images/profile.png" alt="A public page with a name, country, level, streak and the time coded in 30 days" width="620">
</p>

**Share my coding time** on the account page gives you a page at `/u/<name>`,
and a badge for a README:

```markdown
[![Coding time](https://timecodin.com/api/public/users/<name>/badge.svg)](https://timecodin.com/u/<name>)
```

- Add `?days=7` or `?days=365` to the badge to change the period.
- If you also share project names, `?project=<name>` shows the time for one.
- A name, an introduction and a country are optional.
- **Show that I'm open to work** puts a badge beside your name on your page and
  the leaderboard.

**Your picture** is one you upload, or a copy of the one on the account you sign
in with, such as GitHub. The server keeps its own copy, so visitors' browsers
never contact GitHub or Google for it. Without one, a picture is drawn from your
username.

## Your week as a picture

**Share my week** on the overview turns seven days into a picture to post. It
shows your hours, the busiest day, your top languages and how long your AI
agents worked. You can leave the agents out, or add what they cost.

- It is always your own time, also when an organization is open.
- It never names a project, a computer or you.
- It shows the week on screen, or the last seven days when the period is longer
  or shorter.
- Your browser draws it. Nothing is uploaded, and nobody sees it until you post
  it.

## Leaderboards

<p align="center">
  <img src="images/leaderboard.png" alt="The leaderboard, with people's countries, languages and time in the last 7 days" width="620">
</p>

The leaderboard at `/leaderboard` ranks everyone who joined it by time coded in
the last 7 or 30 days. Joining is a separate switch from sharing your page.

Every country and language has a page of its own to share, such as
`/leaderboard/kenya`, `/leaderboard/go` and `/leaderboard/kenya/go`.

- Your country is the one you pick. The server never guesses it.
- Time typed in by hand doesn't count.
- An admin can keep an account off the leaderboard from the **Server** page.

## Groups

Anyone can create a group on the **Groups** page to compare coding time with
others. It needs no organization, and gives nobody access to anyone's dashboard.
Members see each other's name, picture, country, coding time and top languages,
never projects.

| | Private group | Public group |
| --- | --- | --- |
| Who finds it | Only its members | Everyone signed in, in the list of groups |
| How people join | A link its owner makes. A new link ends the one before | Its own address, such as `/groups/night-shift` |
| What a visitor sees | Only the invite | Its name, what it is for and its size, not who is in it |

A private group can't be made public later, because its members didn't agree to
that.

Both kinds of invite take someone new from creating an account to joining, then
show the command that installs TimeCodin.

The owner can remove people. When the owner leaves, the member who joined first
takes over.

## Levels and achievements

| You get | For | At most |
| --- | --- | --- |
| 10 points | An hour of coding | 8 hours a day |
| 10 points | A day you coded | |
| 5 points | A focus session | 4 a day |

Achievements count time, streaks, days, focus sessions, languages and projects.

Both are worked out from your time, including time typed in by hand. They carry
over when you import your history or move to another server.

## If you run the server

Set [`TIMECODIN_PUBLIC_URL`](settings.md#basics). Links to profiles,
leaderboards, groups and invites then show a preview with a picture in chat apps,
and search engines get a sitemap at `/sitemap.xml`. Everything else on the server
asks search engines to stay away.
