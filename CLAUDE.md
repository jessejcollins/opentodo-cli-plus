# Working on otclip

otclip is a Go terminal client for OpenTodo (Bubble Tea v2). The README
covers what it does and how the code is laid out. This file covers how the
work gets done: branches, pull requests and releases.

## Ground rules

- Never put secrets or personal details in the repository: tokens, keys,
  passphrases, the owner's real OpenTodo server address, or their email.
  Examples use `todo.example.com`. Tests and screenshots use the fake server
  (`internal/fakeserver`), whose token and passphrases are dummies.
- Commit and push only when the user asks. Merge a pull request only when the
  user says to merge it.
- Keep README.md up to date with every feature or behavior change, in the
  same pull request.
- Commits use the repository's git email, the GitHub no-reply address. It is
  set in the repo's own git config, because the global config holds a
  personal address. Don't change it.

## Tools

Go is installed in `~/.local/go/bin` and isn't on `PATH`, so start commands
with `export PATH=$HOME/.local/go/bin:$HOME/go/bin:$PATH`. `gh` is
authenticated for GitHub.

Before every commit, run the same checks as CI (`.github/workflows/ci.yml`):

```sh
go vet ./...
go test ./...
gofmt -l .    # must print nothing
```

To try a change by hand, run the fake server and drive otclip in tmux. See
"Development" in the README.

## A feature, from branch to merge

1. Start from an up-to-date `main`: `git switch main && git pull`.
2. Create a branch: `feature/<name>` for features (`feature/focus`,
   `feature/search`, `feature/subtasks`), `docs/<name>` for documentation
   only (`docs/screenshot`).
3. Build the feature with tests, and update the README.
4. Stop and tell the user what changed. Wait for them to ask for a commit.
5. When asked, make one commit. The subject is a sentence ending in a period
   that says what the change does for the user, for example
   `Search open tasks by name with /.` Add a short body for anything not
   obvious. End the message with the co-author line the session provides.
6. Push and open a pull request against `main`:

   ```sh
   git push -u origin feature/<name>
   gh pr create --base main --head feature/<name> --title "…" --body "…"
   ```

   The body lists the user-visible changes. End it with the attribution line
   the session provides.
7. Give the user the pull request link, and wait.
8. When the user says to merge it:

   ```sh
   gh pr merge <number> --merge     # a merge commit, not squash or rebase
   git switch main && git pull
   ```

   CI then runs on `main`. So does the release workflow, which publishes
   nothing unless the version changed.

## OpenTodo's version

The README ("What you need") names the OpenTodo version otclip is developed
against. Check it before every release, and whenever the user mentions a newer
one:

1. Find the latest: `gh release view -R OpenTodoApp/OpenTodo --json tagName`.
2. If it is newer, see what changed since the README's version, in OpenTodo's
   repository: the release notes, `docs/openapi.json` for the calls in
   `internal/api/client.go`, and `docs/sync.md`, `docs/filters.md`,
   `docs/e2ee.md` and `docs/quick-add.md`.
3. If nothing otclip uses broke, raise the README's version (major and minor
   only, such as `v1.18`). If something did, tell the user and fix it first.

This goes in a feature or docs pull request, not the release one.

## Releases

A release is a pull request that only raises the version. The workflow does
the rest. Check [OpenTodo's version](#opentodos-version) first.

1. From an up-to-date `main`, create `release/X.Y.Z` (for example
   `release/0.0.2`).
2. Change `const version` in `cmd/otclip/version.go`. Nothing else goes in
   this pull request.
3. Commit with the message `Release X.Y.Z.` (plus the co-author line), push,
   and open a pull request titled `Release X.Y.Z`. **Its body becomes the
   release notes**, so write it for the people who use otclip, not for
   reviewers (see "Release notes" below).
4. When the user says to merge it, merge it as above. On `main`,
   `.github/workflows/release.yml`:
   - reads the version from `cmd/otclip/version.go`, and stops if the tag or
     release `vX.Y.Z` already exists;
   - runs the tests;
   - builds `otclip-{linux,darwin,windows}-{amd64,arm64}` (`.exe` on
     Windows) and `checksums.txt`;
   - creates the tag `vX.Y.Z` and a GitHub release with those files
     attached. `scripts/release-notes.sh` writes its notes: the release pull
     request's body, a download table, and GitHub's list of the pull
     requests merged since the last release.
5. Watch it finish, then confirm the release and its files:

   ```sh
   gh run list --workflow release.yml --limit 1
   gh run watch <run-id> --exit-status
   gh release view vX.Y.Z
   ```

The file names carry no version, so the README's
`releases/latest/download/<name>` links always fetch the newest release.
Don't rename them. `gh release list` shows the releases so far.

### Release notes

The release pull request's body is the top of the release notes. Write it
from the feature pull requests merged since the last release (`gh pr list
--state merged`), in plain words, for someone deciding whether to update:

```markdown
otclip X.Y.Z <one or two sentences: what this release is about>.

## What's new

### <A feature, named by what it does for you>

<What it does and how to use it: the key, a short example, where it shows.>

## Changes and fixes

- <A key that moved, a change to existing behavior, a fix.>

## Upgrading

<Only when something needs doing, such as a key that moved. Otherwise leave
this section out.>
```

- Lead with what matters most; group small things under "Changes and
  fixes".
- Leave out what only developers see: tests, README edits, the fake server,
  refactors.
- No bare `@word`: GitHub turns it into a mention. Write `` `@label` ``.
- End it with the attribution line as usual: the script leaves that line
  out of the notes.
- Preview the whole notes once the pull request is open, with the branch's
  last commit:
  `GH_REPO=jessejcollins/opentodo-cli-plus scripts/release-notes.sh vX.Y.Z "$(git rev-parse HEAD)"`

## The README pictures

`docs/today.png` (the Today screen), `docs/keys.png` (the `?` list) and
`docs/themes.png` (the theme list, trying One Light) are screenshots the user
takes of `otclip demo` in the Tokyo Night theme. When a change alters one of
these screens, such as a new or moved key, ask them for a new one.
Before adding it, trim the window's edges so nothing behind it shows, and
check that it has no metadata.
