# For coding agents

[CONTRIBUTING.md](CONTRIBUTING.md) is the one guide for people and agents. Read
it before you change anything. This page adds what agents get wrong most.

## Before you start

1. Work on a branch from an up-to-date `main`, never on `main`.
2. Run the three install commands under
   [Setting up](CONTRIBUTING.md#setting-up) in every new clone and worktree.
   Without them the git hooks don't run.
3. For the web app, also read [web/AGENTS.md](web/AGENTS.md) and
   [.impeccable.md](.impeccable.md).

## Before you say it's done

1. Run `pnpm check`, or `pnpm check go`, `web` or `vscode` for the part you
   changed. Read the result, and report what failed or what you didn't run.
2. Add a changeset if people will notice the change.
3. Fill in [the pull request template](.github/pull_request_template.md).
   `gh pr create --body` skips it, so write its headings yourself.

## Only when a person asks for it

- Pushing, opening or merging a pull request.
- Merging a pull request called "Release v…". That puts a version live on
  people's servers.
- Tagging, publishing or deploying. The release workflow does it.

## Never

- Skip the hooks with `--no-verify`, or weaken a check so that it passes. Fix
  the cause, or say why you can't.
- Commit keys, passwords, databases or `.env` files. This repository is public.
- Edit by hand what is generated: `web/src/routeTree.gen.ts`,
  `web/public/licenses.txt`, `CHANGELOG.md` and versions in `package.json`.
