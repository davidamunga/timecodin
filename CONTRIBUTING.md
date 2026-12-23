# Contributing

Thank you for helping. This guide is for people and for coding agents; agents
also read [AGENTS.md](AGENTS.md). Report security problems
[in private](SECURITY.md).

- [Setting up](#setting-up)
- [Where things are](#where-things-are)
- [Commit messages](#commit-messages)
- [Changesets](#changesets)
- [Pull requests](#pull-requests)
- [What checks what](#what-checks-what)
- [Guides and pictures](#guides-and-pictures)

## In short

1. Branch from `main`.
2. Make one change, with its tests and docs.
3. Run `pnpm check`.
4. Commit as `type(scope): what it does`.
5. Run `pnpm changeset` if people will notice.
6. Open a pull request and fill in the template.

## Setting up

You need [Go](https://go.dev/dl/) (the version in `go.mod`), Node.js 24 and
[pnpm](https://pnpm.io/installation).

```bash
pnpm install                              # the tools, and the git hooks
pnpm --dir web install
pnpm --dir editors/vscode install
```

Run the API and the web interface in two terminals:

```bash
go run ./cmd/timecodin serve
pnpm --dir web dev
```

To try the extension:

```bash
cd editors/vscode && pnpm package         # builds timecodin-<version>.vsix
code --install-extension timecodin-<version>.vsix
```

## Where things are

| Folder | What it is | Scope |
| --- | --- | --- |
| `cmd/timecodin` | The program and its commands | `cli` |
| `internal/client`, `internal/agenthook` | What runs on people's computers and sends time | `cli` |
| `internal/api`, `internal/store`, the rest of `internal` | The server and its database | `server` |
| `web` | The web interface. See [web/AGENTS.md](web/AGENTS.md) and [.impeccable.md](.impeccable.md) | `web` |
| `editors/vscode` | The editor extension | `vscode` |
| `deploy`, `Dockerfile` | Installing a server | `deploy` |
| `docs` | The [guides](docs/README.md) | none |

## Commit messages

```
type(scope): what it does

Why, and anything the code doesn't say.
```

- Start with a small letter and a verb: `add`, not `Added` or `adds`.
- At most 72 characters, with no full stop.
- Leave the scope out when a change is about several parts or none.
- Besides the scopes above there are `deps`, for libraries, and `release`, for
  how versions go out.

| Type | For | Changeset |
| --- | --- | --- |
| `feat` | Something new for people | `minor` |
| `fix` | Something that was broken | `patch` |
| `perf` | The same, but faster or smaller | `patch` |
| `refactor` | Code that works the same for people | empty |
| `docs`, `test`, `ci` | Only those | none |
| `build`, `chore` | Tools, libraries, the rest | empty, if CI asks |
| `revert` | Taking a change back | as the change had |

A change that breaks what people have gets a `!`, as in
`feat(server)!: drop SQLite files from before 0.5`, and a `major` changeset.

```
feat(vscode): keep a project's name private
fix(server): show the whole path of files sent without a folder
docs: explain how to move the encryption key
```

## Changesets

A changeset tells people what is new, in the words they will read in the
release notes. It isn't the commit message again.

```bash
pnpm changeset            # asks how big it is, and what to tell them
pnpm changeset add --empty    # when nobody needs to know
```

Commit the file it makes in `.changeset`. Start with a short bold sentence, and
say what people have to do, if anything. CI asks for one when a change touches
what a release contains.

## Pull requests

- **One change each.** Two things that could go out apart are two pull requests.
- **The title is a commit message**, by the same rules. Pull requests are
  squashed, so the title becomes the commit on `main`.
- **The description** follows [the template](.github/pull_request_template.md).
  "What changes", "Why" and "How it was tested" can't be empty.
- **Say what you didn't test**, and what could go wrong.
- **Add your name** to the About page with your first change, at the end of the
  list in [web/src/lib/project.ts](web/src/lib/project.ts).

To check a title and description the way CI does:

```bash
gh pr view --json title,body | node scripts/check-pr.mjs
```

Merging doesn't publish anything. [Releasing](docs/releasing.md) says what does.

## What checks what

| When | What runs |
| --- | --- |
| `git commit` | Formats the files in the commit, and checks the message |
| `git push` | Refuses `main`, and reminds you of a missing changeset |
| `pnpm check` | Formatting, types, tests and builds. `pnpm check go`, `web` or `vscode` runs one part |
| Pull request | All of that, the title and description, the changeset, the installers on Linux, macOS and Windows, and Docker |

The Postgres tests run only when you give them a database that may be wiped:

```bash
TIMECODIN_TEST_PG_DSN='postgres://…' go test ./internal/store ./internal/api
```

[Biome](https://biomejs.dev) formats and checks the TypeScript.
`pnpm --dir web lint:fix` fixes what it can.

After adding or updating a library, build the web app and run
`node scripts/notices.mjs`, which lists the licenses that ship with TimeCodin.

**If a hook can't find `pnpm` or `node`** in an editor or a git app, load them in
`~/.config/husky/init.sh`.

## Guides and pictures

The [README](README.md) is for someone who has never seen TimeCodin, so keep it
short. Everything else goes in one of the [guides](docs/README.md), in one place
only.

- Use plain words and short sentences. Start with what to do, then why.
- Give each command its own block, with nothing in it to remove first.
- Pictures in `docs/images` show the sample data (`timecodin serve -demo`).
  Never use a real person's time.
- Make one picture that suits a light and a dark page. A `<picture>` with two
  versions follows the computer's theme, not GitHub's, so it can show the wrong
  one.
- The app and older versions link to the README's `#quick-start`,
  `#connect-your-editor`, `#encryption`, `#the-server-page` and `#activity`. Keep
  those working.
