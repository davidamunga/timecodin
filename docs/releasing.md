# Releasing

Nobody tags or publishes by hand. A pull request
brings a [changeset](../CONTRIBUTING.md#changesets) when people will notice it.

While `main` has changesets, GitHub keeps a pull request open called
"Release v0.6.0", with the notes. **Merging it releases that version**:

1. Every check in CI runs again. CI doesn't start by itself on that pull request, since GitHub made it.
2. The program is built for Linux, macOS and Windows, with the VS Code extension. The release is published, with its tag.
3. The Docker image goes out.
4. The extension goes to the VS Code Marketplace and Open VSX, if they are set up.
5. The server updates itself, if it is set up. See [Updates](../README.md#updates) for what happens when the new version doesn't start.

The web app, the API and the extension share one version, in the top
`package.json`. If a step fails, use **Re-run failed jobs** on GitHub.

## Setting it up

**Your server.** From your copy of the repository, signed in with the
[GitHub CLI](https://cli.github.com):

```bash
deploy/github-deploy.sh <ssh name of the server> https://time.example.com
```

The server must have been set up with `deploy/install.sh` or have TimeCodin at
`/usr/local/bin/timecodin`, and accept SSH from anywhere. The script gives
GitHub a key that can only run the update, and lets GitHub Actions open pull
requests. To take the key back, run `sudo rm /etc/sudoers.d/timecodin-deploy`
on the server. To approve each deployment yourself, add yourself as a reviewer
of the `production` environment in the repository's settings.

**VS Code Marketplace.** Create the publisher named in
`editors/vscode/package.json`. Under **Trusted Publishing**, add this
repository with the workflow `release.yml` and the environment `editor-stores`.
Then set the repository variable `PUBLISH_VSCODE_MARKETPLACE` to `true`.

**Open VSX**, for Cursor, Windsurf and VSCodium. Sign the publisher agreement
and create a namespace with the same name as the publisher. Save an access
token as the secret `OVSX_PAT` in the `editor-stores` environment, then set the
repository variable `PUBLISH_OPEN_VSX` to `true`.

Tokens there last 90 days, so stop using one after the first release. Ask for
[ownership](https://github.com/eclipse/openvsx/wiki/Namespace-Access) of the
namespace. Then, under **Trusted Publishers** on open-vsx.org, add this
repository with the workflow `release.yml` and the environment `editor-stores`,
and delete the `OVSX_PAT` secret.
