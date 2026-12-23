# Changelog

What changed in each version of the TimeCodin server and program, newest
first. The VS Code extension has [its own](editors/vscode/CHANGELOG.md).

## 0.13.0

### Minor Changes

- **See what each branch cost.** A project's page now shows, for every branch, the time you coded, the time your agents worked and what their tokens cost at list prices. A prompt you give on `main` that ends on a new branch counts toward that branch. It works on the time you already have. In an organization, others don't see the name of a branch that only your agents worked on.

## 0.12.0

### Minor Changes

- **Share your week as a picture.** **Share my week** on the overview draws your hours, busiest day, top languages and AI agents as a picture to copy, download or send from your phone. It never names a project, and it is drawn in your browser, so nobody sees it until you post it.

## 0.11.0

### Minor Changes

- **Track Codex beside Claude Code.** `timecodin agent install` now sets up both, whichever it finds on your computer. You see how long Codex worked, in which project, and what its tokens would cost at list prices. In Codex, type `/hooks` once and trust TimeCodin's hooks. Your prompts and code are never sent. If you already track Claude Code, update `timecodin` and run the command again to add Codex.

### Patch Changes

- **Links to a leaderboard no longer show people's names in their picture.** Every leaderboard now has the same picture, instead of one with this week's top three.
- **Small fixes to the web app.** Keyboard shortcuts such as ⌘K are easier to read, the weekly goal on Progress lines up with its title, and an address that doesn't exist no longer causes a hidden error in the browser.

## 0.10.0

### Minor Changes

- **A front page for visitors.** It says what TimeCodin is, shows a sample week and has a button to sign up. The server's admin turns it on in Settings on the Server page; until then visitors get the sign-in form as before. On servers that let anyone sign up, public profiles, About, Help and What's new now have a sign-up button too, and `/signup` and `/register` work.

### Patch Changes

- **The Light theme no longer mixes in dark colors.** On a computer in dark mode, opening an address that doesn't exist could lose the theme you picked. From then on, grey text was too pale to read and some controls were black, until you reloaded.

## 0.9.0

### Minor Changes

- **Leaderboards and groups have one address for everyone, without your
  username.** Copy the link from the page and share it: visitors are invited to
  sign in and join, and a public group's link shows its name and size in a picture
  of its own. Old links still work.

### Patch Changes

- **The Server page is easier to find.** If you run the server, open it from a button on your Account page, from the ⌘K menu, or with `G` then `V`.
- **Small things work better, above all on phones.** Buttons and tabs are easier
  to tap, questions such as "Delete this group?" say what will happen in
  TimeCodin's own dialog, and dotted words like "Focus sessions" explain
  themselves when you tap them. A wrong address or a failed page now shows a way
  back, the Account page has links to its sections, and the keyboard can skip
  the top bar. TimeCodin also has an icon for your phone's home screen.
- **Long names fit on phones.** Leaderboards, groups and profiles no longer cut
  off or cover long names, countries and links, and their buttons stay readable
  with large text. A profile picture that can't load shows your pattern instead,
  descriptions in Arabic and Hebrew read the right way, and big numbers have
  separators.
- **TimeCodin now says what it is in a new line: time tracking for Developers and
  Agents.** You'll see it on the sign-in and About pages, in link previews and in
  the VS Code Marketplace.
- **The web app feels right on phones.** Tapping a field no longer zooms the page
  on an iPhone, taps respond at once without a gray flash or a stuck highlight,
  and the bar behind the clock follows your theme. Pages clear the notch when the
  phone is held sideways, and the top bar fits small screens and large text.
- **Change your mind as fast as you like.** Quick clicks on a menu, a list or a switch all count now, and the last one is always the one that's saved. A setting you change just before you leave the page is saved too. You can click the page as soon as a dialog starts to close, and Escape still works if you open it again halfway.
- **Pages hold still while they load.** On a slow connection, buttons and text no
  longer jump when fonts, numbers or your profile arrive. The sign-in button also
  stays put when a password is wrong.

## 0.8.0

### Minor Changes

- **There is an About page and a Help page.** About says what TimeCodin is and who makes it. Help answers what people ask most: connecting a computer, time that doesn't show up, how time is counted, and what is sent. Both are open to everyone, and linked from the header or footer with TimeCodin on GitHub.
- **A faster, calmer app.** Pages, charts and the ⌘K palette appear at once instead of growing and sliding into place, and dialogs open more quietly. Setup now tells you when your computer connects, answered invitations fold away instead of making the page jump, and a reached weekly goal or new level is marked once, the next time you look. With reduced motion on, things still fade softly and loading spinners keep turning.
- **See which version you are on, and what is new.** The foot of every page shows the server's version and leads to a new What's new page, which lists the changes in each version.
- **Countries have flags, and you can search them.** A country shows its flag on the leaderboard, in groups and on public pages. Picking one is now a box you type in, with every country in it and yours first; it also understands "UK", "USA" and other names people use. The leaderboard opens on your own country, with Everywhere one step away. If you haven't chosen a country, the one your computer's clock is set to is suggested when you join. On Windows, which has no flags of its own, they come from a small font on your server.
- **Project names and secrets are encrypted in the database.** The names of projects, branches, files, folders and computers, and the secrets the server has to use again, are encrypted before they are stored. A copy of the database or a backup no longer tells what anyone works on. The first start makes a key next to a SQLite database and encrypts what is there. **Save a copy of that key somewhere else**: backups don't include it, and without it the names can't be brought back. The README says [where it is](https://github.com/davidamunga/timecodin#encryption). Postgres is encrypted once you give the server a key.

  This changes the database. To go back to an older version, also put back the copy from before the update: older versions show encrypted names as they are stored, and two-step sign-in doesn't work with them. Backups and update copies made before this version stay readable, so delete those you don't need.

  Forwarding from a Postgres server now also sends dependencies.
- **Real logos.** Languages, editors, machines and AI agents now show their own logo beside their name: on the overview, project pages, public profiles, the leaderboards and the agents page. Editors also go by their real names, so `vscode` reads VS Code.
- **A shorter overview, and a page for your progress.** The overview now opens with your day: a timeline, and one line with your time today, weekly goal, streak and focus. The period you pick comes right below, with a usual day and what your coding agents cost in the sentence under the total. Your level, goal, streak, the past year, the hours you code, milestones and achievements have moved to a new Progress page beside it (`G` then `P`), where they are always your own, also inside an organization.
- **Find people on the leaderboard, use your own picture, say you are open to work, and see AI spend beside your time.** Search the leaderboard by name, and page through everyone on it instead of only the first 100. Upload a picture of your own on the Account page: your browser crops and shrinks it first, so the original photo, and where it was taken, never leaves your computer. Switch on "Show that I'm open to work" for a badge on your public page and the leaderboard; it is off until you choose it. The overview now shows what your coding agents' tokens cost each day, on each project and for each hour you coded, at list API prices, and project pages show it too. Claude Opus 5.6 and Sonnet 5.6 were counted at the prices of Opus 5 and Sonnet 5; they now have their own, and a model without a known price is left out instead of guessed.
- **Less leaves your computer.** The editor extension now sends where a file is inside its project, such as `src/app.ts`, instead of its full path. For work you can't name, run `timecodin private on` in the project's folder, or "Make This Project Private" in the editor: the server then gets a made-up name, and no branch or file names. [How it works](https://github.com/davidamunga/timecodin#connect-your-editor).

  Each computer needs the new `timecodin` program for this. A "Hide files" rule that starts with `/` doesn't match files sent the new way: start it with the project's name or a folder inside it instead.
- **See who changed what on your server, and on your account.** The Server page now lists what admins did, changes to how people sign in, repeated wrong passwords, updates and backups. Your account page lists your own sign-ins and security changes, including anything an admin did to your account. It never records the names of your projects or computers, and starts empty: nothing from before this version is in it. Whoever runs the server can also ask its admins to sign in with two steps, with a switch on the Server page that is off until you turn it on. [What is kept, and for how long](https://github.com/davidamunga/timecodin#activity).
- **A Server page that says how your server is doing.** It now has four parts: an overview with what needs a look, such as a missing backup, a full disk, failed emails or someone guessing passwords; accounts, with search; activity; and settings. You can also suspend an account: it is signed out and kept off the leaderboard and its public page, nothing is deleted, and you can let it back in. If your backups go to a folder of your own, name it with `-backups`. [More about the Server page](https://github.com/davidamunga/timecodin#the-server-page).
- **Setting up takes three short steps.** After signing up, a small guide asks who you are, gives you the one command that connects your computer, and waits with you until your first code arrives. It moves on by itself, every step can be skipped, and it comes back until your time arrives or you say "later".

  **Your own TimeCodin starts with one command.** `curl -fsSL https://timecodin.com/install.sh | TIMECODIN_LOCAL=1 sh` installs it, starts it, connects your computer and opens it in your browser, already signed in, to choose a password. No copying an API key. On any new server, `timecodin serve` prints a link that does the same; it works once, and stops being offered when the account has a password.
- **Today starts at your midnight.** The total in the editor's status bar and in `timecodin today` followed the server's clock, so on a server in another time zone it started over in the middle of the day or night. It now follows your computer's time zone. The dashboard also remembers your zone, so the weekly email, your streak on your public page, and WakaTime tools use your days too. Times were always stored the same way everywhere, so nothing you recorded changes.

  A server on Windows no longer refuses time zones.

## 0.7.0

### Minor Changes

- **Emails can go through Loops.** `timecodin loops` asks for your Loops API key,
  makes the two templates TimeCodin needs, and prints the setting to start with.
  Password resets, invites, security notices and weekly reports then go out
  through your Loops account. Any mail server still works as before.
- **Profiles, a leaderboard by country, groups, levels and achievements.** Add a name, an introduction and a country to your public page. Your picture comes from the account you sign in with, such as GitHub, or is drawn from your username. Join the new leaderboard to be ranked with everyone else on the server who joined, worldwide or in your country. Every country and language has its own page to share, such as `/leaderboard/kenya/go`. Links to leaderboards, public profiles, groups and invites show a preview with a picture in chat apps, and search engines find the public pages. Create private or public groups to compare coding time with friends. Their invites take someone new from signing up to joining and installing TimeCodin. Your overview now shows your level and achievements. All of it is off until you turn it on. If you had a public profile, you are not on the leaderboard until you join it, and that now also goes for the leaders list that WakaTime tools read.

### Patch Changes

- **The editor extension is easier to find.** Its page in the VS Code Marketplace
  now says what it does, and links to timecodin.com and to where you can report a
  problem.

## 0.6.0

### Minor Changes

- **The editor extension goes to the VS Code Marketplace.** It has a new publisher,
  so editors see it as another extension. If you already have it, run the command
  on your Account page once more, which replaces it. That works for Cursor,
  Windsurf and VSCodium too.
- **A new look for the whole web app**, with a new logo and type. The overview
  leads with the week's total and works on every screen size, in light and dark.
  The weekly email matches it, and the Rules page no longer says there are no
  rules when there are some that match nothing yet.

## 0.5.0

- **One command connects a computer.** Every server hands out an install script
  for Mac, Linux and Windows. It gets the program, adds the editor extension and
  signs in. No Go tools, no `sudo`.
- **A guide for new accounts:** the empty overview shows that command and ticks
  off each step as it happens.
- The VS Code extension is now a file in each release, with the same version.
- `-public-url` must be right if you set it: the install scripts use it.

## 0.4.0

- **Update notice:** the server asks GitHub about once a day whether a newer
  version is out, and tells its admin what is new and what to run. It installs
  nothing. Turn it off with `-update-check=false`.
- The Server page shows which version is running.
- On phones, a long organization name no longer makes the page wider than the
  screen.
- Updated the tool that packages the VS Code extension, for four security
  alerts in its libraries. None were in the server or the extension.

## 0.3.0

- **A [server guide](docs/self-hosting.md)** from an empty server to TimeCodin
  on your own domain with HTTPS, with or without Docker.
- **Docker images** for ordinary and ARM servers come with each release, with a
  Compose file that sets up HTTPS.
- **An install script** for servers without Docker, with a nightly backup.
- `timecodin restore` puts a backup back, and keeps what was there.
- `timecodin backup` can write to a folder, and keep only the newest copies.
- `timecodin health` says whether the server answers. Checks that find it well
  are no longer logged.

## 0.2.0

The first numbered release.

- **Updates:** `sudo timecodin update` gets the newest release, copies the
  database, restarts the server, and goes back to the old version if the new
  one doesn't start. `timecodin update -check` only looks.
- **Security review:** nobody joins an organization without saying yes, sign-in
  guessing is limited per account too, and only owners can make admins.
- **Storage limits** for servers with open sign-up: `-max-stored` and
  `-max-db-mb`. They are on by default with `-signup`.
- **Email:** weekly reports, password resets, invites and security notices,
  through any mail service.
- **Invite people by username**, and accept or decline an invitation in the
  dashboard.
- `timecodin user password <name>` sets a password from the server.
- **Licenses:** the licenses of everything inside TimeCodin come with each
  release and are linked at the foot of every page. The icons are now Lucide's.
- **Fixed:** the overview crashed when a new period put the projects in another
  order.
