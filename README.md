<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
    <img src="docs/logo-light.svg" alt="otclip" width="271" height="80">
  </picture>
</h1>

<p align="center"><strong>OpenTodo, right in your terminal.</strong></p>

<p align="center">
  <a href="https://github.com/jessejcollins/opentodo-cli-plus/releases/latest"><img src="https://img.shields.io/github/v/release/jessejcollins/opentodo-cli-plus?label=release" alt="Latest release"></a>
  <a href="https://github.com/jessejcollins/opentodo-cli-plus/actions/workflows/ci.yml"><img src="https://github.com/jessejcollins/opentodo-cli-plus/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

otclip (*OpenTodo CLI Plus*) is a fast, keyboard-driven client for
[OpenTodo](https://open-todo.app), the self-hosted task manager. It's made
for the daily routine: work through **Today**, push what can wait to
tomorrow, skip a repeat, pull something forward from **Upcoming**, and jot
down new tasks, all without reaching for the mouse.

![otclip's Today view in a terminal: Today's focus, Overdue and today's tasks, with the selected task highlighted and the shortcut bar at the bottom](docs/today.png)

## Highlights

**Plan your day**

- **Today, Upcoming and the Inbox**, one `tab` apart, grouped by day with
  overdue tasks first.
- **Today's focus**: pick up to three tasks with `f`. They head your lists
  here and on every other device, just like in OpenTodo.
- **A focus timer**: `F` starts a Pomodoro, Flowtime or Countdown session on
  a task. It's the session that OpenTodo shows on your phone and in the
  browser, and the time you work is logged on the task.
- **One key per action**: complete, move to tomorrow or today, skip a repeat,
  move to any day or project, set a priority or delete. Every change can be
  **undone** with `ctrl+z`, and redone with `ctrl+y`.
- **Several tasks at once**: mark them with `x`, and the next key works on
  them all.
- **Ask Claude** to plan for you with `I`: "fill the gaps in my afternoon".
  You see every change before it's made, and can save the prompts you use
  daily.

**Capture in seconds**

- **Quick-add** speaks OpenTodo's language, with a live preview as you type:
  `Call mom tomorrow 4pm p1 #Family`. Type `#`, `@` or `~` to pick a
  project, label or energy level from a list.
- **Edit in the same language**: `F2` fixes a title and can also change the
  date, priority, project and labels in one line.
- **Add from the shell** with `otclip add`, from a script or a launcher.

**Stay organized**

- **Search** with `/` by name, `@label` or `#project`, even for tasks that
  aren't in any list.
- **Saved views** from OpenTodo open with `g v`, laid out the way you set
  them up. **Built-in views** open with `g V`: by priority, by energy,
  repeating tasks and more, with nothing to set up.
- **Subtasks**, **labels**, **notes**, **deadlines**, **estimates**,
  **energy levels** and **This Evening**: all there, all a key away.

**Private by design**

- **End-to-end encryption** is fully supported. otclip decrypts and encrypts
  on your computer and never sends your server your task content in
  plaintext.
- **Nothing goes to an AI** unless you turn on [asking Claude](#asking-claude)
  yourself.
- **Your token stays yours**: read it from your password manager, an
  environment variable or a private file.

**Fits your setup**

- **Themes**: Tokyo Night, Dracula, Catppuccin, Nord and the other palettes
  OpenTodo ships, or your terminal's own colors.
- **Prints lists** for scripts and status bars: `otclip today`, `inbox` and
  `upcoming`, as text or JSON.
- **A demo** to try it all on a made-up account, with nothing to set up.
- **Updates itself**: when a new release is out, otclip asks whether to
  install it, and does so only if you say yes.

## Quick start

1. **[Download otclip](#download-a-ready-made-program)** for your system (or
   [build it](#build-from-source) with Go).
2. **Try it without an account**:

   ```sh
   otclip demo
   ```

3. **Connect it to your OpenTodo**: [create an API token](#1-create-an-api-token)
   in OpenTodo, then run the setup, which asks three questions:

   ```sh
   otclip init
   ```

4. **Start it**:

   ```sh
   otclip
   ```

   Press `?` at any time to see every key.

## Contents

- [Installation](#installation)
  - [What you need](#what-you-need)
  - [Download a ready-made program](#download-a-ready-made-program)
  - [Build from source](#build-from-source)
  - [Staying up to date](#staying-up-to-date)
- [Getting started](#getting-started)
  - [Try the demo](#try-the-demo)
  - [Connect to your OpenTodo](#connect-to-your-opentodo)
- [Using otclip](#using-otclip)
  - [A tour of the screen](#a-tour-of-the-screen)
  - [Keyboard shortcuts](#keyboard-shortcuts)
  - [Today, Upcoming and the Inbox](#today-upcoming-and-the-inbox)
  - [More lists](#more-lists)
  - [Adding tasks](#adding-tasks)
  - [Editing a task](#editing-a-task)
  - [Repeating tasks](#repeating-tasks)
  - [Today's focus](#todays-focus)
  - [Focus timer](#focus-timer)
  - [Subtasks](#subtasks)
  - [Several tasks at once](#several-tasks-at-once)
  - [Asking Claude](#asking-claude)
  - [Searching](#searching)
  - [Saved views](#saved-views)
  - [Built-in views](#built-in-views)
  - [Moving to a date and time](#moving-to-a-date-and-time)
  - [Moving to a project](#moving-to-a-project)
  - [Labels](#labels)
  - [Notes](#notes)
  - [Deadlines](#deadlines)
  - [Estimates](#estimates)
  - [Energy](#energy)
  - [This Evening](#this-evening)
  - [Someday](#someday)
  - [Duplicating a task](#duplicating-a-task)
  - [Settings and themes](#settings-and-themes)
- [Using otclip from the shell](#using-otclip-from-the-shell)
- [Configuration](#configuration)
- [End-to-end encryption](#end-to-end-encryption)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Credits and license](#credits-and-license)

---

## Installation

### What you need

- **An OpenTodo server and an account on it.** otclip is developed against
  OpenTodo v1.36.
- **An API token** for that account. [Getting started](#connect-to-your-opentodo)
  shows you how to create one.
- **A terminal with Unicode symbols and color.** Nearly every modern
  terminal qualifies. Colors look best with 24-bit "true color" (Windows
  Terminal, iTerm2, kitty, GNOME Terminal and most others) and are
  approximated elsewhere.

That's all if you download otclip. To build it yourself, you also need
Go 1.26 or later.

### Download a ready-made program

Every [release](https://github.com/jessejcollins/opentodo-cli-plus/releases)
comes with otclip ready to run. Pick the file for your system:

| Your system               | File to download           |
| ------------------------- | -------------------------- |
| Linux, x86-64             | `otclip-linux-amd64`       |
| Linux, ARM 64-bit (Pi, …) | `otclip-linux-arm64`       |
| macOS, Apple silicon      | `otclip-darwin-arm64`      |
| macOS, Intel              | `otclip-darwin-amd64`      |
| Windows, x86-64           | `otclip-windows-amd64.exe` |
| Windows, ARM              | `otclip-windows-arm64.exe` |

#### Linux and macOS

Set `FILE` to the file for your system (e.g. `otclip-linux-amd64` or `otclip-darwin-arm64`), then paste the rest. It downloads
otclip, checks it against the release's `checksums.txt`, and installs it as
`otclip` in `~/.local/bin`:

```sh
FILE=otclip-linux-amd64
URL=https://github.com/jessejcollins/opentodo-cli-plus/releases/latest/download
curl -fL -O "$URL/$FILE" -O "$URL/checksums.txt"
grep " $FILE\$" checksums.txt | sha256sum -c    # macOS: | shasum -a 256 -c
chmod +x "$FILE" && mkdir -p ~/.local/bin && mv "$FILE" ~/.local/bin/otclip
otclip version
```

- The check should print the file name followed by `OK`. If it prints
  anything else, don't use the file.
- Make sure `~/.local/bin` is on your `PATH`, or move otclip to
  `/usr/local/bin` instead.
- On macOS, a file downloaded with a browser (rather than `curl`) is blocked
  the first time with "cannot be verified". Clear that with
  `xattr -d com.apple.quarantine otclip`.

#### Windows

1. Download the `.exe` and rename it to `otclip.exe`.
2. Put it in a folder on your `PATH`.
3. Run it in Windows Terminal.

Windows may warn about an unrecognized app the first time. Choose
**More info → Run anyway**.

You can also **double-click** `otclip.exe` in Explorer, or start it from a
shortcut. otclip makes sure you can read what it says before its window
closes:

- If it isn't set up yet, it offers to set it up right there (the same
  questions as [`otclip init`](#2-run-otclip-init)) and then opens your
  tasks.
- If it can't start, or you run a command such as `otclip status` from a
  shortcut, the window stays open until you press Enter.
- Quitting (`Q`) closes the window.

> **Note:** a program started from Explorer doesn't run your shell's
> profile. If otclip reads its token from `OPENTODO_TOKEN`, set that variable
> for your Windows account (**Edit environment variables for your account**
> in the Start menu), not only in your PowerShell profile. The same goes for
> a `token_command` that needs something only your profile puts on the
> `PATH`.

### Build from source

With Go 1.26 or later:

```sh
go install github.com/jessejcollins/opentodo-cli-plus/cmd/otclip@latest
```

This puts `otclip` in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure
that folder is on your `PATH`.

Or build from a clone:

```sh
git clone https://github.com/jessejcollins/opentodo-cli-plus.git
cd opentodo-cli-plus
go build -o otclip ./cmd/otclip
```

> **Tip:** if your shell says `go: command not found`, Go isn't installed or
> isn't on your `PATH`. Install it from [go.dev/dl](https://go.dev/dl/).
> Distribution packages such as Ubuntu's `golang-go` are often too old.

### Staying up to date

You don't have to keep checking: each time it starts, otclip quietly asks
GitHub whether there's a newer release, and it asks again each time you open
the list of keys (`?`), so one that comes out while otclip is running shows
up there too. If there is one, the bottom of the screen asks:

```
↑  otclip 0.0.6 is available (this is 0.0.5). Update now?
   y  update and restart otclip    any other key  not now
```

- **`y`** downloads the release for your system, checks it against the
  release's `checksums.txt`, puts it in place of the otclip you're running
  and starts it again. Your settings and stored encryption key are kept. If
  anything goes wrong (a failed download, a checksum that doesn't match, a
  folder you can't write to), your otclip is left as it was and the error
  says where to download the release yourself.
- **Any other key** says no for now. `↑ 0.0.6 available` stays at the right
  of the header, `?` and `otclip status` mention it, and you can update
  whenever you like with `otclip update`.

If a warning or the list of keys is on the screen when the check answers,
the question waits until it is gone. Each release is asked about once.

`otclip update` does the same from the command line: it checks, asks
`Update now? (y/n)`, and installs. `otclip update --yes` doesn't ask, for
scripts.

otclip never downloads or installs anything without your yes. The check is a
single request to GitHub's public list of this project's releases, carrying
only otclip's name and version: nothing about you, your server or your
tasks. `?` asks at most once a minute, however often you open it. If you're
offline, it stays silent. To turn the check off, set `update_check = false`
in the [configuration](#configuration); `otclip update` still works.

To be told about a new release without being asked to install it, turn off
[**Self-update**](#self-update) in the settings (`,`).

A few setups can't update in place, and otclip doesn't offer it there: a
system with no ready-made release (build from source instead) and
`go run`. If otclip is in a folder you can't write to, such as
`/usr/local/bin`, run `sudo otclip update`, or install the release the same
way you installed the first one. On Windows, the old program is kept as
`otclip.exe.old` until the next start, because a running program can't be
deleted there.

---

## Getting started

### Try the demo

```sh
otclip demo
```

This opens otclip on a made-up account that lives inside the program: two
weeks of tasks, with something in the Inbox, Today and Upcoming, a focus for
the day, projects, labels, subtasks, repeating tasks, notes and saved views.
Every key works, so go ahead and try anything.

- **Nothing is saved.** The demo reads no config file, contacts no server,
  and forgets your changes when you quit. Your own OpenTodo is never touched.
  The one exception is [asking Claude](#asking-claude): if you turn that on,
  the made-up tasks go to your real Claude account.
- The header shows `demo` where your server's name would be.
- What you change in the settings (`,`) lasts until you quit.

| Option              | What it does                                                    |
| ------------------- | --------------------------------------------------------------- |
| `--theme ID`        | start in a [theme](#settings-and-themes), such as `tokyo-night` |
| `--date YYYY-MM-DD` | pretend it's that day instead of today                          |
| `--encrypted`       | make the account end-to-end encrypted (the header shows 🔒)     |

The demo is also the way to take **screenshots of otclip** without showing
your own tasks. With `--date`, the lists look the same whenever you take
them:

```sh
otclip demo --date 2026-12-06 --theme dracula
```

### Connect to your OpenTodo

#### 1. Create an API token

In OpenTodo's web app, open **Settings → Integrations → API tokens → New
token**.

- Give it a name you'll recognize, such as `otclip on laptop`.
- Choose the access level **Full**. A **Read** token can look around, but
  every change will be refused.
- Copy the token (it starts with `ot_`). OpenTodo shows it only once.

#### 2. Run `otclip init`

`otclip init` asks three questions, checks the connection, and unlocks
encryption if your account uses it:

```text
$ otclip init
Configuring otclip (/home/you/.config/otclip/config.toml)

OpenTodo server address (e.g. https://todo.example.com): todo.example.com

otclip needs an API token. Create one in OpenTodo under
Settings → Integrations → API tokens (access level "Full").

Where should otclip read it from?
  1) store it in the config file (readable only by you)
  2) a command that prints it, e.g. `pass show opentodo` or `op read op://…`
  3) the OPENTODO_TOKEN environment variable (nothing is stored)
Choose [1]: 1
API token (input hidden):

Saved /home/you/.config/otclip/config.toml
Connected to https://todo.example.com as Ada (token scope: full).

This account uses end-to-end encryption.
Encryption passphrase (input hidden):
Unlocking…
Unlocked. The account key is stored in /home/you/.config/otclip/keys/3f9a….json (readable only by you).
Run `otclip lock` to remove it.

All set. Run `otclip` to start.
```

- **Server address**: you can leave out `https://`; otclip adds it.
- **Where the token comes from**: option 1 is the simplest. Option 2 keeps
  the token in your password manager. Option 3 stores nothing and reads
  `OPENTODO_TOKEN` every time otclip starts. See
  [Where your token comes from](#where-your-token-comes-from).
- **Encryption**: the passphrase question only appears if your account uses
  end-to-end encryption.

You can run `otclip init` again at any time to change the server or token.
Your current answers are offered as defaults.

#### 3. Start otclip

```sh
otclip
```

If something isn't working, `otclip status` shows what otclip is connected
to.

---

## Using otclip

### A tour of the screen

**The header** shows your three lists, **Inbox**, **Today** and
**Upcoming**, with how many tasks each holds. otclip opens on Today. After
them come the [saved view](#saved-views) or search you have open, a spinner
while otclip talks to the server, 🔒 when encryption is on, and your
server's name.

**Each task** takes two lines:

- The first line has the title. At the right are a repeat marker with its
  rule (`↻ every weekday`, or `↻¹` for
  [one occurrence on its own](#repeating-tasks)), its
  [estimate](#estimates) (`◷ 15m`), how overdue it is (`Dec 3`) and its time
  (`09:30`). A long rule is shortened, and on a narrow screen only `↻` is
  shown, so the title keeps its room.
- The second line has the project (`#Work`, or `Inbox`) and labels
  (`@errands`), then whichever of these apply:

  | Mark          | Meaning                                                          |
  | ------------- | ---------------------------------------------------------------- |
  | `§ Bills`     | its section, in a [project's list](#more-lists)                  |
  | `⚑ due today` | the [deadline](#deadlines), red once the day has come            |
  | `↯ deep`      | the [energy](#energy) it asks for                                |
  | `☾ evening`   | set for [This Evening](#this-evening), shown outside that group  |
  | `◌ someday`   | parked in [Someday](#someday)                                    |
  | `◔ 1/3`       | how many of its [subtasks](#subtasks) are done                   |
  | `◔ 1/3 ↻`     | and they [reopen](#reopening-subtasks) each time it repeats      |
  | `≡`           | it has [notes](#notes)                                           |

- The circle's color is the **priority**: red for p1, yellow for p2, blue
  for p3 and gray for p4. If the colors are hard to tell apart, turn on
  [Accessibility](#accessibility) to see `p1` to `p4` instead.
- A **subtask** in the same group as its parent is indented under it.
  Anywhere else, it names its parent (`↳ Plan the trip`).
- The **selected task** has a bar on its left and a slightly different
  background.
- Press `V` for a **compact view** with one line per task, and `V` again to
  go back.

**When you change a task**, it shows what is happening while otclip saves,
then the list redraws with the task where it now belongs. A task that is
leaving lingers for a moment, so you can see where it went:

- **Complete** it (`c`): `✓`, and the title struck through.
- **Move** it to a day, a project or This Evening, or **skip** it (`T`, `t`,
  `s`, `m`, `K`, `E`, or `F2` with a date or `#project`): the title dims,
  and `>`, `>>`, then `>>>` point to where it's going (`>>> Tomorrow`).
- **Delete** it (`delete`): a red `✗`, and the title struck through in red.
- **Change something in place** (priority, labels, notes, estimate, energy,
  deadline or title): the title stays, and the new value (`p2`,
  `+ @errands`) shows at the right.
- **Reopen** a completed subtask: an open circle again.

**The bar at the bottom** shows the keys that apply to the selected task,
as colored keycaps: green to complete, yellow for today and focus, orange
for tomorrow, pink to skip, cyan to move or edit, purple for a new task,
and red to delete. It adapts as you go: `K` appears only for repeating
tasks, `T` and `t` hide when the task is already due that day (or
[repeats](#repeating-tasks) there anyway), `^Z` and `^Y` appear once
there's something to undo or redo, and `f` reads `unfocus` for a task in
today's focus. A shortcut with two keys shows both, each on its own
keycap (`L` or `@`): press either one. After `p`, the numbers have the colors
of the priorities they set. `^` stands for `ctrl`. Press `?` to see every key,
with otclip's version.

### Keyboard shortcuts

Press `?` in otclip for this list at any time. Does your terminal or another
app keep one of these keys for itself? [Choose another](#custom-shortcuts).

![otclip's list of keyboard shortcuts, opened with ?: columns for Task, Edit, Move around and View, then the places g goes](docs/keys.png)

**Getting around**

| Key                 | What it does                                                       |
| ------------------- | ------------------------------------------------------------------ |
| `j` `k` or `↓` `↑`  | move down and up                                                   |
| `g i` `g t` `g u`   | go to the Inbox, Today or Upcoming: press `g`, then the letter     |
| `g n` `g o` `g c`   | go to [Anytime, Someday or Completed](#more-lists)                 |
| `g x`               | go to the [Trash](#more-lists), where `r` restores a task          |
| `g l` / `g P`       | pick a label or a project, and see [its open tasks](#more-lists)   |
| `g v`               | open a [saved view](#saved-views)                                  |
| `g V`               | open a [built-in view](#built-in-views)                            |
| `g F`               | open the [Focus screen](#focus-timer)                              |
| `g g` / `G`         | first / last task (also `home` / `end`)                            |
| `ctrl+d` / `ctrl+u` | half a page down / up (also `pgdn` / `pgup`)                       |
| `tab` / `shift+tab` | next / previous list: Inbox, Today, Upcoming                       |
| `` ` `` (backtick)  | next list, like `tab`                                              |
| `enter`             | show or hide the details: notes, project, labels, subtasks, repeat |
| `→`                 | open the selected task's [subtasks](#subtasks)                     |
| `←` or `h`          | go back from the subtasks                                          |
| `/` or `ctrl+k`     | [search](#searching) by name, `@label` or `#project`               |
| `V`                 | switch between the compact and roomy layout                        |

**Getting things done**

| Key             | What it does                                                                         |
| --------------- | ------------------------------------------------------------------------------------ |
| `c`             | complete, with its open subtasks (a repeating task moves on)                         |
| `T`             | move to today                                                                        |
| `t`             | move to tomorrow                                                                     |
| `K`             | skip this occurrence (repeating tasks only)                                          |
| `R`             | [stop repeating](#repeating-tasks): the task stays, on its date (repeating tasks only) |
| `o`             | [reopen the subtasks](#reopening-subtasks) each time it repeats, or stop (repeating tasks with subtasks) |
| `f`             | add to [today's focus](#todays-focus), or take it out                                |
| `F`             | start a [focus session](#focus-timer) on it                                          |
| `E`             | put in [This Evening](#this-evening), or take it out                                 |
| `n`             | park in [Someday](#someday), or bring it back                                        |
| `s`             | [schedule](#moving-to-a-date-and-time): a day, a time or both: `fri`, `tomorrow 12pm` |
| `m` or `#`      | [move to another project](#moving-to-a-project), or the Inbox                        |
| `delete`        | delete, with its subtasks (asks first; they go to the Trash); `backspace` works too  |
| `ctrl+z`        | undo the last change (press again to undo more)                                      |
| `ctrl+y`        | redo what you undid (press again to redo more)                                       |

**Marking [several tasks](#several-tasks-at-once)**

| Key                   | What it does                                         |
| --------------------- | ---------------------------------------------------- |
| `x` or `space`        | mark the selected task, or take its mark off         |
| `shift+↓` / `shift+↑` | mark a range of tasks                                |
| `ctrl+a`              | mark every task in the list                          |
| `esc`                 | take all the marks off                               |

**Adding and changing**

| Key             | What it does                                                   |
| --------------- | -------------------------------------------------------------- |
| `q`             | [add a task](#adding-tasks)                                    |
| `a`             | add a subtask to the selected task                             |
| `F2`            | [edit](#editing-a-task) the title, and more in quick-add words |
| `1` `2` `3` `4` | set the priority; `p1` to `p4` work too: `p`, then the number  |
| `L`, `@` or `l` | add or remove a [label](#labels)                               |
| `N`             | write or edit the [notes](#notes)                              |
| `d`             | set the [deadline](#deadlines)                                 |
| `e`             | set the [estimate](#estimates)                                 |
| `Y` or `~`      | set the [energy](#energy) it asks for                          |
| `D`             | [duplicate](#duplicating-a-task) it, with its open subtasks    |

**Everything else**

| Key             | What it does                                        |
| --------------- | --------------------------------------------------- |
| `ctrl+r`        | refresh now (otclip also refreshes every 2 minutes) |
| `I`             | [ask Claude](#asking-claude) to plan your tasks     |
| `g s` or `,`    | [settings](#settings-and-themes): theme, shortcuts… |
| `?`             | show every key, and otclip's version                |
| `Q`             | quit; asks first: `Q` again, `enter` or `y` quits   |

**Changes feel instant.** The task is marked right away and the selection
moves on to the next one, so `c c c` completes three tasks in a row. A task
that moves out of its section (from Overdue to today, into today's focus or
This Evening, or back out) leaves the selection where it was, on the next
task. Each task leaves the list a moment after its own key, once the server
has confirmed it, however many more you change meanwhile. If something goes
wrong, the error shows in red at the bottom and the task is left as it was. An
undo that fails stays on the list, so `ctrl+z` can try it again.

**Redo** makes the change you just undid again, for every kind of change
`ctrl+z` can undo. Making a new change leaves nothing to redo.

### Today, Upcoming and the Inbox

otclip opens on **Today**. `tab` goes to the list on the right and
`shift+tab` to the one on the left, round and round: Inbox, Today, Upcoming.

**Today** lists your open tasks due today or earlier, plus those whose
deadline has come, in this order:

1. [**Today's focus**](#todays-focus)
2. **Overdue**
3. today's tasks, by part of the day (morning, unspecified, afternoon), then
   by time, priority and your manual order from OpenTodo
4. [**This Evening**](#this-evening)

**Upcoming** also starts with Today's focus, then lists the open tasks due in
the next 14 days, grouped by day. You can change how far ahead it looks with
`upcoming_days`. A repeating task appears once, on its next date.

**The Inbox** holds the tasks that have no project and no plan yet, in your
manual order from OpenTodo, just like OpenTodo's own Inbox.

- A due date, a start date, Someday, or a week, month or quarter counts as a
  plan and takes a task out of the Inbox. A deadline alone doesn't.
- So sorting a task is one key: `t` or `T` gives it a day, `s` a day and a
  time, and `m` a project. `ctrl+z` brings it back.
- Subtasks stay under their parent, whatever their own dates.
- If your Inbox has sections in OpenTodo, the tasks are grouped by section.
- Each row says how long the task has waited (`added 3 days ago`).

Completed and deleted tasks don't appear in any of the three lists, and
neither do [kept subtasks](#subtasks). An undated task in a project isn't in
any of them either. [More lists](#more-lists) show all of these: Completed,
the Trash, Anytime and each project.

### More lists

Press `g`, then a letter, for OpenTodo's other lists. Each opens in place of
your list, with its name and count in the header, like a
[saved view](#saved-views): `esc` goes back, `tab` goes on to the next
list, and every task key works.

| Keys  | List          | What it shows                                                      |
| ----- | ------------- | ------------------------------------------------------------------ |
| `g n` | **Anytime**   | open tasks with no date, deadline, start or sector, by project     |
| `g o` | **Someday**   | the tasks you've [parked](#someday), by project                    |
| `g c` | **Completed** | what you finished, newest first, by day; `c` reopens a task        |
| `g x` | **Trash**     | deleted tasks, the most recently deleted first                     |
| `g l` | a label       | pick a label, then see its open tasks, by day                      |
| `g P` | a project     | pick a project, then see its open tasks, by day                    |

- The label and project lists show how many open tasks each one has. Type
  to narrow them, and press `enter` to open one.
- **A label's or a project's tasks** are in the order of Today and then
  Upcoming: **Overdue**, **Today** (with those whose deadline has come),
  **This Evening**, then each later day, however far ahead. Tasks with no date
  come last. A subtask with no date of its own stays with its parent. If the
  project has sections in OpenTodo, each task names its own (`§ Bills`).
- **Adding a task there**: one you add with `q` in a project's or a label's
  list gets that project or label, and one added in Someday is parked there,
  as in OpenTodo. The line under the prompt shows what it gets (`→ #Home`)
  before you type anything. Typing another `#project`, or a date in Someday,
  wins; a typed `@label` is added to the list's own.
- Anytime and Someday leave out tasks assigned to someone else, as OpenTodo
  does.
- Anytime also leaves out a project whose **Show in Anytime** is switched off
  in OpenTodo, such as a shopping list, and its sub-projects. Their tasks
  stay in the project's own list.
- **Subtasks in Anytime**: one with no date of its own is left out while a
  task above it has a date, a deadline, a start or a time sector, or is
  blocked by another task. You find it under that task, as in OpenTodo.
- Completed leaves out what you skipped, and tasks closed with **Won't do** in
  OpenTodo.
- **In the Trash**, `r` restores the selected task, with the subtasks that
  were deleted along with it, and `ctrl+z` puts them back in the Trash.
  Nothing else changes a deleted task, and otclip never deletes anything for
  good: empty the Trash in OpenTodo.
- The Trash is fetched when you open it, so it says "Loading the Trash…"
  for a moment.

### Adding tasks

Press `q` and type a task the way you would in OpenTodo:

```text
Call mom tomorrow 4pm p1 #Family @phone every week
```

A preview under the input shows the title and everything otclip understood
(date, priority, project, labels, repeat) before you press `enter`.

- A task added in **Today** without a date is due today.
- One added in a [project's or label's list](#more-lists) gets that project or
  label.
- One added in the **Inbox** or **Upcoming** gets only what you type. With no
  date and no project it goes to the Inbox, and the line at the bottom says
  where it went.
- A new task that lands in the list you're in is selected, ready for your
  next key.

**Suggestions as you type.** Start a word with `@`, `#` or `~` and the
labels, projects or energy levels it can stand for are listed under the
line, narrowing with each letter:

```text
+ New task  Call mom #fa
 ┃ #Family
```

- `↑` `↓` choose one, and `tab` puts it in the line, followed by a space.
  `enter` does too while the word is incomplete; once it already names
  the project or label (`#family`), `enter` adds the task.
- Names with spaces are written with dashes (`@waiting-for`). A
  sub-project shows its parent (`#Docs  in Home`), and is written
  `#Home/Docs` when another project has the same name.
- For a label no one has yet, the last choice says *new label*: the label
  is created when the task is added.
- `esc` hides the list for that word; a second `esc` cancels.
- A `#word` that names no project says so, as it stays in the title
  (`Fix bug #123`).

**Which parser reads your line?** By default (`quick_add = "auto"`), otclip
uses your server's own parser, which knows OpenTodo's full grammar. On an
**encrypted** account it uses a built-in parser instead, because sending the
line to the server would reveal the title. The built-in parser understands:

| You type                                                                   | Meaning                                                                 |
| -------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `p1` … `p4`                                                                | priority                                                                |
| `~deep` `~medium` `~low` `~minimal`, or any start of them (`~d`, `~mi`)    | the energy the task asks for                                            |
| `+30` `+30m` `+45min` `+2h` `+1h30` `+1.5h`, and `45min` `2h`              | the estimate; `+30` is minutes (`+3d` and `+2w` are dates)              |
| `#project`                                                                 | an existing project: its name, or the start of one (`#trav`)            |
| `#Home/Docs`                                                               | the sub-project *Docs* of *Home*                                        |
| `@label`                                                                   | a label, created if it doesn't exist                                    |
| `every week` `every wednesday 8am` `every mon, fri`                        | a [repeat rule](#repeat-rules), and a time after it                     |
| `every 1/1` `every jan 1`                                                  | every year on that date, starting with the next one                     |
| `today` `tomorrow` `mon`…`sun` `next fri` `+3d` `+2w` `12-24` `2026-12-24` | the date, at the end of the title                                       |
| `4pm` `4:30pm` `16:30`, optionally after `at`                              | the time                                                                |
| `by fri` `deadline 12-24`, after the date and time                         | the [deadline](#deadlines)                                              |
| `tonight` `this evening`                                                   | [This Evening](#this-evening), today                                    |
| `"Next Friday"`                                                            | words in double quotes stay in the title as typed, without the quotes   |

As in OpenTodo:

- A project name ignores case, spaces, `-` and `_` (`#homegarden` and
  `#home-garden` both find *Home Garden*). The start of a name works when
  only one project starts that way; otherwise the word stays in the title.
- The first priority, project or estimate on the line counts, and a second
  one stays in the title. The last energy counts.
- A comma or semicolon after a word is fine: `Call Ana p2, @phone`.

To choose a parser yourself, set `quick_add` to `"server"` or `"local"` in
the [configuration](#configuration).

#### Repeat rules

The built-in parser reads OpenTodo's rules: `every day`, `every 2 weeks`,
`every weekday`, `every mon, wed and fri`, `every 15th`, `every last day`,
`every 2nd tuesday`, `every last sunday of march` and `every 3 days after
completion`. They can end with `for 5 times` or `until 12/31`.

- `every 2nd week` is every 2 weeks, and so for days, months and years.
  `every 2nd`, or `every 2nd day of the month`, is the 2nd of each month.
- A time after the rule, or before it, is the task's time: `Staff meeting
  every wednesday 8am`. A priority, `#project` and the rest can follow too.
- Without a date, the task is due on the rule's first date: today if the rule
  falls on it, unless the time you typed has passed. A date you type wins:
  `Staff meeting every wednesday 12/16`.

### Editing a task

`F2` opens the selected task's title for editing, and reads the line the
same way quick-add does. So besides fixing the title, you can say what else
should change:

```text
Buy milk tomorrow p1 @errands #Home
```

- The preview shows the title and what otclip understood, once the line
  differs from the title. `enter` saves it all, and a single `ctrl+z` puts it
  all back.
- **A date** moves the task, as `s` does: a day on its own keeps the time,
  and a [repeating task](#repeating-tasks) moves as a whole.
- **`by fri`** sets the [deadline](#deadlines), **`p1`…`p4`** the priority,
  **`~deep`** the [energy](#energy), **`+30m`** the [estimate](#estimates),
  and **`every …`** the repeat rule. `every 1/1` or `every jan 1` repeats
  the task every year on that date, and moves it to the next one. With another
  rule, the task keeps its date if the rule falls on it, and moves to the
  rule's next date if not. (Your server's own parser always moves it to the
  rule's first date.) `every wednesday 8am` sets the time too.
- **`#project`** moves the task and its subtasks, as the `m` key does.
- **`@label`** *adds* a label and keeps the ones the task has. Use `L` to
  take one off.
- **The same suggestions** as when adding appear under the line for `@`,
  `#` and `~` words.
- **Only changing the date or priority?** Clear the title and type just
  `fri`, `p2`, `#Work` or several of them, such as `fri p2`: the title stays
  as it was. To rename a task to such a word, put it in double quotes:
  `"Friday"`.
- Words that aren't quick-add stay in the title, as when adding: `Fix bug
  #123` keeps `#123` if you have no project of that name.

### Repeating tasks

otclip follows OpenTodo's rules, so the app and otclip always agree. A
repeating task's row shows `↻` and its rule, such as `↻ every weekday`.

- `c` completes **this occurrence**, and the series moves on to its next date.
- `t`, `T` and `s` move **the whole series**, which then repeats from its new
  date: a weekly task moved from Saturday to Monday comes back every Monday.
  Its deadline and start date move by the same number of days.
- A series can't move onto a day whose occurrence is already done, skipped
  or on its own (see below). otclip says so and leaves the series where it
  is, as OpenTodo does.
- `t` and `T` don't move a task to the day it repeats on anyway, and the bar
  doesn't offer them then: completing it (`c`) or skipping it (`K`) brings
  it there. So `t` isn't for a task due today that repeats tomorrow, and `T`
  isn't for an overdue task that repeats today. An overdue task catches up
  when you complete or skip it: it goes to its next date, or, when that has
  already passed, to the first one after today. So a daily task one day late
  repeats today and `T` isn't offered; two or more days late, it repeats
  tomorrow and `T` is. An overdue task can always go to tomorrow with `t`,
  and `s` moves any task to any day.

  OpenTodo says when a task repeats next, and otclip asks ahead of time, so
  the keys don't wait for it. If you press `t` or `T` before the answer is
  in, the task is marked as moved right away, and the mark comes off again,
  with the reason, when it repeats on that day anyway.
- `K` skips this occurrence. Skips don't count toward "for N times".
- With an OpenTodo server older than v1.27, `c` and `K` ask before they move
  an overdue task that repeats every day to a day later than it should. Those
  servers count "today" by their own date, not yours, and a server running in
  UTC is already on tomorrow in your evening ([OpenTodo issue
  #3501](https://github.com/OpenTodoApp/OpenTodo/issues/3501)). `y`
  completes or skips it anyway. Any other key cancels, and otclip says which
  of `T` or `t` puts the task where it belongs: instead of the skip, or
  after completing it. Updating OpenTodo fixes the dates, and then nothing
  asks.
- `R` stops the repeat. The task stays, on the date and time it has now, and
  becomes a one-time task. The occurrences you already completed stay in
  Completed. To change the rule instead of removing it, press `F2` and type a
  new one after the title, such as `every friday` or `every friday 8am`.
- `o` makes the [subtasks reopen](#reopening-subtasks) each time the task
  repeats.
- `ctrl+z` after completing reopens the occurrence; after a skip, it moves the
  series back; after `R`, it puts the rule back.

**An occurrence on its own.** An occurrence can stand apart from its series:
one moved by itself in OpenTodo's app, or a completed one you reopened with
`ctrl+z`. It shows `↻¹` instead of `↻`, and its details explain
(`this occurrence only, moved from Fri Dec 4 · the series repeats every
day`). `c`, `t`, `T` and `s` act on that occurrence alone, and `R` works
only on the series itself.

### Today's focus

Today's focus is OpenTodo's short list for the day: up to three tasks you've
picked to do first. In otclip they sit at the top of both **Today** and
**Upcoming**, in the order you added them. The focus is the same everywhere:
in otclip, in the app and in OpenTodo's other clients.

- Press `f` on a task to add it, and `f` again to take it out. It works in
  Upcoming too, so you can pull a task forward into today's focus. A fourth
  task is refused until you take one out. `ctrl+z` undoes the change.
- A task in the focus is listed only there, with its date if it isn't due
  today (`Dec 9`).
- The focus belongs to a day: tomorrow it starts empty again, and completed
  tasks drop out of it.
- The focus is yours alone, even for tasks in shared projects.

<details>
<summary>How it's saved, and two small differences from the app</summary>

OpenTodo keeps the focus on your personal "review" record, which its REST
API can't write. So otclip sends the change through OpenTodo's
[sync protocol](https://github.com/OpenTodoApp/OpenTodo/blob/main/docs/sync.md),
the way OpenTodo's Obsidian plugin does, and reads it back to confirm. That
needs an API token with **Full** access. The focus holds only task ids,
which OpenTodo never encrypts, so nothing about your tasks is sent.

otclip doesn't know two of your OpenTodo settings:

- **Day start.** If your day starts after midnight (at 04:00, say), otclip
  still starts it at midnight, so between midnight and your day start the
  app and otclip disagree about which day's focus to show.
- **Bento.** With Bento, OpenTodo lists the focus by Large, Medium and Small
  slot. otclip lists it in the order the tasks were added. A task added from
  otclip gets a slot by its estimate in the app.

</details>

### Focus timer

Work on one task at a time, with a timer. Press `F` on a task to start a
session on it. The Focus screen shows the task, its next open subtask, the
time left, and how long you've worked in focus today. `g F` opens the screen
without starting anything: on the session that runs, or on the first task of
[today's focus](#todays-focus).

It's OpenTodo's own Focus, so you have **one session on all your devices**.
Start it here, and your phone and the browser show the same task and the same
time left; pause it there, and it's paused here. Each stretch of work becomes
a time entry on the task. Breaks aren't logged.

| Key             | What it does on the Focus screen                                                       |
| --------------- | -------------------------------------------------------------------------------------- |
| `space`         | start, pause or resume; once a session is over, the next step: the break, or a session |
| `enter` or `c`  | complete the task, and go on to the next one in today's focus                          |
| `b`             | go on a break without waiting for the end, or come back from one early                 |
| `n`             | the next task in today's focus                                                         |
| `s`             | stop the session                                                                       |
| `+` / `e`       | 5 or 15 more minutes, for ten minutes after a session ends                             |
| `m`             | change the timer, while no session runs                                                |
| `,`             | the timer's settings                                                                   |
| `esc`           | go back to your list; the session goes on                                              |

**The first time**, otclip reads through your account's history to find your
session and settings. With a long history that takes a few minutes, and the
screen shows how far it is. It happens once, in the background: go back to
your list and work on, or quit, and it carries on from there next time.

There are three timers, as in OpenTodo:

- **Pomodoro**: sessions of 25 minutes, with 5 minutes off in between, and 15
  after the fourth.
- **Flowtime**: counts up until you stop, also from one task to the next, and
  then offers a break to match: a minute for each five you worked.
- **Countdown**: asks how long first, from 5 minutes to 3 hours (`40`,
  `1h30`), and offers the last length again.

While you're in a list, the time left stays in the header, on the task's row
and in the window's title. Once the time is up, otclip says so at the bottom,
and the header keeps saying it for ten minutes.

- **Another task**: `F` on a different task ends the session that runs and
  starts one there. `ctrl+z` goes back to the first, with its time. Flowtime
  carries on instead, as one session.
- **Completing the task** ends its session, wherever you complete it.
- **Quitting otclip** doesn't end the session: it goes on in OpenTodo, and
  otclip picks it up when you start it again.

**Settings.** In `,` → **Focus timer** (or `,` on the Focus screen), you can
change the timer, all the lengths, whether breaks and sessions start by
themselves, and the sound. They're OpenTodo's settings, so they change on all
your devices. The sound is your terminal's bell, once (short) or until you
press a key (long, for ten seconds at most). It starts out off. With otclip
open on two computers, only the one you used the timer on last rings.

<details>
<summary>What it needs, and how it's shared</summary>

- The timer needs an API token with **Full** access and OpenTodo 1.20 or
  later.
- OpenTodo keeps the session in your synced preferences, which its REST API
  doesn't return. So otclip reads and writes it through the
  [sync protocol](https://github.com/OpenTodoApp/OpenTodo/blob/main/docs/sync.md),
  as the app does. That hands out every change in your account, which is why
  the first time takes a while. otclip keeps only the session and the timer's
  settings. From then on, it asks only for what's new: every 30 seconds during
  a session, and otherwise as often as otclip refreshes.
- With `refresh_interval = "0"`, otclip looks for changes from your other
  devices only when you open the Focus screen, press a key on it, or start
  otclip.
- The session and the time entries hold ids and times, never your task's
  title or notes.
- Without a connection, a session that runs still counts down and ends on
  time, but you can't start or pause one.
- OpenTodo's background noise, break reminder and phone notifications stay in
  its apps.

</details>

### Subtasks

otclip handles subtasks the way OpenTodo does.

- **In the lists**, a subtask appears in Today and Upcoming by its own date,
  and in the Inbox under its parent. In the same group as its parent, it's
  indented under it; elsewhere, it names the parent (`↳ Plan the trip`).
- **Progress**: a task with subtasks shows how many of its direct subtasks
  are done, with a ring that fills up: `○ 0/3`, `◔ 1/3`, `◑ 2/3`, `● 3/3`.
- **Details**: `enter` on a task lists its subtasks, open ones first, and
  shows its parent if it has one.
- **Working through them**: `→` on a task shows its subtasks in place of the
  list, open ones first and completed ones under **Done**. The header shows
  where you are (`› Plan the trip`).
  - The usual keys act on the selected subtask: `c` completes it (or reopens
    one that's done), and `t`, `T`, `s`, `K`, `f`, `F2`, `N`, `L`, `1`–`4`,
    `delete` and `ctrl+z` work as anywhere else.
  - `a` adds another subtask. `q` and `m` belong to top-level tasks, so they
    do nothing here.
  - `→` on a subtask with its own subtasks goes a level deeper.
- **Going back**: `←` (or `h`) goes up a level with the parent selected, and
  `esc` goes all the way back to the list. `tab` and `/` also leave.
- **Adding**: `a` adds a subtask to the selected task, in the same quick-add
  language as `q`. It goes in its parent's project (a `#project` you type is
  ignored, and otclip tells you), and it has no date unless you type one.
- **Completing**: `c` on a task also completes its open subtasks, at every
  depth, unless you've turned off **Complete subtasks with parent** in
  OpenTodo (**Settings → Tasks → Completing tasks**). `ctrl+z` reopens them
  all. A repeating task moves to its next date and leaves its subtasks alone,
  unless they [reopen](#reopening-subtasks).
- **The last one**: completing a task's last open subtask offers to complete
  the parent too. Press `enter` to complete it, or any other key to keep it
  open. otclip always asks, even with **Complete parent after subtasks**
  turned on in OpenTodo.
- **Kept subtasks**: with **Complete subtasks with parent** turned off, a
  completed task's open subtasks are *kept*. Like OpenTodo, otclip leaves them
  out of its lists and counts, but they still show in the parent's progress.
- **Deleting**: `delete` on a task moves its subtasks to the Trash as well, and
  the question says how many. `ctrl+z` brings them all back.
- **Moving** to another project takes the subtasks along. Moving to another
  date with `t`, `T` or `s` moves only the task.

#### Reopening subtasks

A repeating task such as "Weekly review" can be a checklist you go through
each time. Press `o` on it, and every time it repeats, its completed subtasks
open again. Press `o` again to stop. It's the same setting as **Reopen
subtasks when it repeats** in OpenTodo, so the apps follow it too.

- **Where it shows**: the task's row has a `↻` after its progress
  (`◔ 1/3 ↻`). Its details (`enter`) say **On repeat: subtasks reopen** or
  **subtasks stay done**.
- **Completing** the task says how many subtasks opened again. One `ctrl+z`
  takes back all of it: the task returns to its date, and the subtasks you had
  completed are completed again.
- A subtask with a repeat rule of its own follows that rule instead.
- It needs OpenTodo 1.21.1 or newer, and a task with subtasks. Habits don't
  have it.

### Several tasks at once

Press `x` (or `space`) on each task you want to change. A marked task shows
`●`, and the bar at the bottom counts them. The next key then works on all
of them instead of the selected task:

- `c`, `t`, `T`, `K`, `R`, `o`, `f`, `E`, `n`, `1` to `4` and `delete` work
  right away.
- `s`, `m`, `L`, `d`, `e`, `Y` and `p` ask once, for all of them. A time on its
  own (`s`, then `3pm`) leaves each task on its own day. In the labels, one
  that only some of the tasks have is added to the others.
- `f`, `E` and `n` put in the tasks that aren't there yet. When they all are,
  they take them out. `o` works the same way. Today's focus still holds three
  at most.
- A single `ctrl+z` undoes the whole change.

`shift+↓` and `shift+↑` mark a range, `ctrl+a` marks the whole list, and
`esc` takes the marks off. They also come off when you open another list, or
once the tasks go somewhere (done, moved, deleted). After a change in place,
such as a priority or a label, they stay for your next key.

Editing (`F2`), notes (`N`), duplicating (`D`) and adding a subtask (`a`)
work on one task at a time. In the [Trash](#more-lists), `r` restores every
marked task. If some of the changes fail, otclip says how many and why, and
`ctrl+z` undoes the others.

### Asking Claude

Press `I`, say what you want in your own words, and Claude suggests changes
to your tasks:

```text
Fill the gaps in my day between noon and 5pm, with only the tasks that
don't repeat. Start with the ones that already have a time today. Two tasks
at the same time is fine, three is not.
```

The answer is a list of changes to check, each with what it was, what it
would become and often why:

```text
✦ Your afternoon is full from noon, around the dentist at 14:00.

 ┃ ✓ Send the invoice to the printers  yesterday → today 12:00  Overdue
   ✓ Review the launch checklist       no time → 13:00          Before the dentist
   ○ Water the tomatoes                no time → 15:00          ↻ repeats
```

`space` (or `x`) leaves a change out or puts it back, `enter` makes the ones
marked `✓`, and `esc` makes none. `e` goes back to the prompt to ask
differently. A single `ctrl+z` undoes everything that was made.

**What you need**: [Claude Code](https://claude.com/claude-code), the
`claude` command, installed and signed in on this computer. otclip runs it
for you, and each question counts toward your Claude plan or API usage like
any other. Without the command, `I` only says that Claude Code isn't
installed and nothing is sent; the rest of otclip works as always.

**What Claude can change**: a task's date, time, deadline, estimate,
priority, energy, project, labels and This Evening. It can't add, complete,
delete or rename tasks. Changes to [repeating tasks](#repeating-tasks) start
unchecked whatever the prompt said, because a new date or time moves the
whole series.

**Which tasks it sees**: all your open tasks, up to 400 (the earliest dates
first). To ask about only a few, [mark them](#several-tasks-at-once) first.

**Writing a prompt**: `enter` asks. For a new line, press `shift+enter`
(`alt+enter` in terminals that can't tell it from `enter`), or paste several
lines at once. While Claude works, `esc` stops it and keeps your text.

#### Favorite prompts

`ctrl+s` while writing a prompt, or `s` on the list of changes, saves it
under a name. `I` then lists your favorites: `enter` asks one right away, `e`
opens it to change first, and `delete` removes it. `n` writes a new one.

They're kept in a note called **otclip prompts** in OpenTodo, so you have
them on every computer, and can also edit them in OpenTodo: each heading is a
prompt's name, with the prompt under it. On an encrypted account the note is
encrypted like any other. Saving needs a **Full** token.

#### What is sent, and to whom

Asking Claude is off until you turn it on: the first `I` explains this and
asks. From then on, each question sends **Anthropic**, through your own
Claude account:

- your prompt, the date and time, and the name of the list on screen;
- the titles of your open tasks, with their dates, repeats, estimates,
  deadlines, priorities, energy, projects, labels and focus;
- the names of your projects and labels.

It never sends your notes, your server's address, your API token or your
keys, and nothing is sent except when you ask.

On an **end-to-end encrypted** account, this is the one place where otclip
lets task titles leave your computer unencrypted. Your OpenTodo server still
only sees ciphertext, but Anthropic sees what you send it.

Claude only gets that text, and can only answer with suggestions. It runs
without tools, files or connectors, so it can't reach your computer or your
OpenTodo, even if a task's title (in a shared project, say) tells it to.

To turn it off again, choose **Ask Claude** in the
[settings](#settings-and-themes), where you can also choose
[the model and its effort](#ask-claude).

### Searching

Press `/` (or `ctrl+k`) and start typing part of a task's name. The list
shows matching open tasks as you type: from the Inbox, Today and Upcoming,
and also undated tasks in projects and tasks further ahead than Upcoming
looks.

- **Every word counts**, in any order and case: `milk buy` finds "Buy oat
  milk".
- **Best matches first**: names where your words start a word come first.
  Then dated tasks by date, overdue first, then undated ones. Each result
  shows its date.
- **Search by label** with `@`: `@errands` lists every open task with that
  label, and `@errands milk` narrows it to those with "milk" in the name.
  - The line below names the labels your word matches. A label is found from
    the start of its name (`@err`), in any case. Once you've typed a whole
    name, only that label counts: `@wait` doesn't also match `@waiting`.
  - For a label with a space, type `-` or `_` instead: `@waiting-for` finds
    "waiting for".
  - Two labels find the tasks that have both. `@` on its own finds every task
    with a label.
- **Search by project** with `#`: `#Christmas` lists every open task in that
  project, subtasks and undated tasks included, and `#Christmas gift` those
  with "gift" in the name.
  - It works like labels: found from the start of the name (`#chr`), a whole
    name means only that project, and `-` or `_` stands for a space
    (`#home-repairs`).
  - `#inbox` lists the tasks in no project, and `#` on its own lists every
    task in one. Archived projects aren't found.
  - Combine it with a label: `#Christmas @errands`.
- **While typing**, `↑` `↓` choose a result, and `esc` cancels.
- **`enter` keeps the results**, and every task key works on them. `/`
  changes the search.
- **`esc` closes the results** and takes you to the selected task in the
  Inbox, Today or Upcoming, whichever lists it. `tab` closes the search and
  switches list.

The search runs on your computer over the tasks otclip has loaded, so on an
encrypted account nothing you type is sent anywhere.

### Saved views

Press `g` then `v` to list the views you've saved in OpenTodo. Each shows
how many open tasks it holds, and `★` marks the ones pinned to your
sidebar, which come first. Type to narrow the list, choose with `↑` `↓`,
and press `enter`. The view opens in place of your list, with its name and
count in the header.

otclip lays a view out the way you set it up in OpenTodo:

- **Grouping**: by project (a sub-project as `Work › Client A`), by due date
  (*Earlier*, today, tomorrow, each later day, *No date*), by deadline, by
  priority, by label (a task appears under each of its labels), or none.
- **Order**: by due date, priority, creation date, deadline, title or your
  manual order, in the view's direction. Tasks without the date being sorted
  by come last. A view ordered by urgency or a custom field is shown by due
  date.
- **Completed tasks**: if the view shows them, they appear in a *Completed*
  group at the end, and `c` on one reopens it.
- **Nest subtasks**: if it's on, subtasks are indented under their parent.

Every task key works in a view. A task that no longer matches after a change
leaves the view. A task added with `q` has no date unless you type one, and
appears only if it matches. `esc` closes the view, `tab` closes it and goes
to the next list, and `/` closes it to search.

The view's query is worked out on your computer, by OpenTodo's own rules, so
this works on an encrypted account too. If a query names a label, project or
section you no longer have, a note above the tasks says so
(`No label named "calls"`).

<details>
<summary>What otclip doesn't do with views</summary>

- It only shows views. Create, change and delete them in OpenTodo.
- Dashboards aren't listed, and a board view is shown as a list.
- It can't work out queries that use tracked time (`tracked > 1h`), custom
  fields, workspaces, desk requests, `billable`, `available`, or another
  member's name (`assigned: sam`; `assigned: me` works). Such a view is
  marked in the list and explains why instead of showing tasks, so you never
  see results that differ from OpenTodo's.
- `this week` starts on Monday, OpenTodo's default. If you chose another
  first day of the week in OpenTodo (Settings → Account → Language and region
  → Date and time), set [`week_start`](#configuration) to match.

</details>

### Built-in views

Press `g` then `V` (`Shift+V`) for views that otclip brings itself. They open,
and work, like [saved views](#saved-views), but they exist only in otclip:
nothing is added to your OpenTodo account.

| View                                  | What it shows                                                              |
| ------------------------------------- | -------------------------------------------------------------------------- |
| **Priority 1** to **Priority 3**      | tasks with that priority                                                   |
| **Priority 4 (no priority)**          | tasks with no priority set                                                 |
| **Energy: deep** to **minimal**       | tasks that ask for that much [energy](#energy)                             |
| **No energy**                         | tasks with no energy level                                                 |
| **No due date**                       | tasks with no due date, also those in [Someday](#someday)                  |
| **No estimate**                       | tasks with no [estimate](#estimates)                                       |
| **Repeating**                         | [repeating tasks](#repeating-tasks), habits included                       |
| **Not repeating**                     | all the others                                                             |
| **Subtasks reopen on repeat**         | repeating tasks whose subtasks [open again](#reopening-subtasks) each time |
| **Subtasks stay done on repeat**      | repeating tasks with subtasks that don't                                   |

- They list open tasks only, without subtasks, in the order of Today and
  then Upcoming, as [a label's or a project's list](#more-lists) does. **No
  due date** goes by project.
- Habits aren't in **Subtasks stay done on repeat**, because OpenTodo doesn't
  offer them the setting.
- The last two are a quick way to check that setting: `o` on a task changes
  it, and the task moves from one view to the other.

### Moving to a date and time

Press `s` and type a day, a time, or both in either order. As you
type, the line below shows how otclip reads it
(`→ Tomorrow · Thu Dec 3 at 12:00`).

| You type                                        | The task moves to                        |
| ----------------------------------------------- | ---------------------------------------- |
| `tomorrow`, `fri`, `+3`, `12-24`                | that day, keeping its time of day        |
| `tomorrow 12pm`, `tomorrow noon`, `fri at 9:30` | that day, at that time                   |
| `3pm`, `16:00`, `noon`                          | that time, on the day it's due           |
| `tomorrow no time`, `all day`                   | that day (or the same one), with no time |

- **A day** is `today`, `tomorrow`, a weekday (`fri`, `friday`, `next fri`),
  a number of days or weeks ahead (`+3`, `3`, `+3d`, `+2w`) or a date
  (`12-24`, `12/24`, `2026-12-24`). Anything else, such as `next week` or
  `in 10 days`, is read by the server's date parser. Only those words are
  sent, never the task.
- **A time** is `4pm`, `4:30pm`, `4 pm`, `16:00`, `noon`, `midday` or
  `midnight`, optionally after `at`. A number on its own means days, not a
  time: `3` is three days from today.
- A time on its own keeps the task's day. For a task that's overdue or has
  no date, it means today.
- `no time`, `all day` and `anytime` remove the time.
- `t` and `T` change only the day, and keep the time.
- A [repeating task](#repeating-tasks) takes the new time for the whole
  series.

### Moving to a project

Press `m` (or `#`) to pick a project. The list shows the Inbox and your
open projects in OpenTodo's order, with the task's current one marked. Type
to filter (`wo` finds `#Work`), choose with `↑` `↓`, and press `enter` to
move it (`esc` cancels). `ctrl+z` moves it back.

- The task's **subtasks** move with it.
- A **subtask** moved on its own leaves its parent and becomes a task of its
  own in the new project, because OpenTodo keeps subtasks in their parent's
  project.
- The task leaves its **section**, since sections belong to a project.
- A **repeating** task moves as a whole series.
- On an **encrypted** account, moving a task into a project someone else
  shares with you writes its title and notes in plaintext, so the people you
  share with can read them, as OpenTodo does. Moving it back to one of your
  own projects encrypts them again.

### Labels

A task's labels show under its title (`@errands`). Press `L` (or `@`) to change them:

- The list shows every label, the task's own first with a `✓`. Type to
  narrow it (a leading `@` is fine) and choose with `↑` `↓`.
- `enter` on a label the task **doesn't have** adds it. `enter` on one it
  **has** (`✓`) takes it off. `esc` cancels.
- **To create a label**, type a name no label has and press `enter` on
  `+ create @name`. It's made and added to the task. Names that differ only
  in case, or in `-` and `_` for spaces, count as the same label, so you
  won't make a second "errands" by accident.
- `ctrl+z` puts the task's labels back. A label you created stays, for other
  tasks.
- On an **encrypted** account, a new label's name is encrypted on your
  computer, like a task's title.

`L` changes one label at a time; press it again for another. You can also
label a task while adding it (`Buy milk @errands`), and list a label's tasks
with [`/` and `@label`](#searching). To rename, recolor or delete labels, use
OpenTodo's app.

### Notes

A task with notes shows `≡` under its title, and `enter` shows them in its
details. Press `N` to write or edit them:

- The editor opens with the task's notes and the cursor at the end. It grows
  as you type, up to eight lines, then scrolls.
- **`enter` saves.** For a new line, the bar at the bottom names the key that
  works in your terminal:
  - `shift+enter` in terminals that can tell it apart from `enter` (those with
    the kitty keyboard protocol, such as kitty and Ghostty);
  - `alt+enter` everywhere else, such as VS Code's terminal (where
    `shift+enter` saves);
  - `ctrl+j` also works, unless your terminal keeps it for itself (VS Code
    uses it to hide its panel).
- Pasted text keeps its line breaks.
- `esc` cancels. Saving the notes **empty** removes them. `ctrl+z` puts them
  back.
- On an **encrypted** account, notes are encrypted on your computer, like the
  title. Notes otclip couldn't decrypt can't be edited, so they're never
  overwritten.

### Deadlines

A task can have two days. Its **date** is when you plan to work on it, set
with `t`, `T` and `s`. Its **deadline** is when it must be done by: a report
you plan to write on Tuesday that your boss needs on Friday.

A task with a deadline shows it under its title (`⚑ due Dec 11`), in red
once the day has come. Press `d` to set or change it:

| You type                       | Deadline                                |
| ------------------------------ | --------------------------------------- |
| `today`, `tomorrow`            | that day                                |
| `fri`, `friday`, `next fri`    | the next Friday                         |
| `+3`, `+3d`, `+2w`             | 3 days or 2 weeks from today            |
| `12-24`, `12/24`, `2026-12-24` | that date, the next time it comes round |
| `none`                         | no deadline                             |

- The line under the prompt shows how otclip reads what you typed, or why it
  can't be saved.
- `esc` leaves the deadline as it was, and `ctrl+z` puts the old one back.
- **The date and the deadline are independent**: setting a deadline never
  moves the task, and `t`, `T` and `s` never move the deadline. The one
  exception is moving a [repeating task](#repeating-tasks) as a whole: its
  deadline moves by the same number of days.
- A task shows up in **Today** once its deadline has come, whatever its
  date. In the **Inbox**, a deadline alone doesn't count as sorting a task.
- **In quick-add**, write `by` or `deadline` before the day, after the date
  if there is one: `Send the report tomorrow by fri`. With a time
  (`Call back by 5pm`, `Pay tax by fri 5pm`) it sets the due date and time
  instead, because a deadline has no time.

### Estimates

A task with an estimate shows it at the right of its title (`◷ 15m`), before
its day and time. Press `e` to set or change it:

| You type                        | Estimate          |
| ------------------------------- | ----------------- |
| `45`, `45m`, `45min`            | 45 minutes        |
| `2h`, `2 hours`                 | 2 hours           |
| `1h30`, `1h30m`, `1:30`, `1.5h` | 1 hour 30 minutes |
| `none` (or `0`)                 | no estimate       |

- The line under the prompt shows how otclip reads what you typed, or why it
  can't be saved. An estimate can be up to 7 days.
- `esc` leaves the estimate as it was, and `ctrl+z` puts the old one back.
- **In quick-add**, write the estimate after a `+`: `+30` (minutes), `+30m`,
  `+2h`, `+1h30`. `45min` and `2h` work without the `+`.

OpenTodo's calendar draws a task that has a due time as a block of this
length.

### Energy

OpenTodo's energy levels say how much energy a task asks for, so you can
pick your next task by how much you have left. Press `Y` to set it:

- Choose **Deep**, **Medium**, **Low**, **Minimal** or **None** by its letter
  (`d`, `m`, `l`, `i` or `n`), or with `↑` `↓` and `enter`. The task's current
  level has a tick. `esc` leaves it as it was.
- The task then shows its level under its title, such as `↯ deep`. **None**
  takes the level off.
- **Minimal** is the level below Low, for days when little else works. In
  OpenTodo you give it a name of your own (**One more level**, in **Settings →
  Features**). otclip always calls it minimal. It needs OpenTodo v1.34 or
  later.
- `ctrl+z` puts the old level back.
- **In quick-add**, type `~deep`, `~medium`, `~low` or `~minimal` (or just
  `~d`, `~m`, `~l` or `~mi`).
- A [saved view](#saved-views) can filter by it: `energy: low & today` lists
  today's easy wins.

OpenTodo shows the level on its own rows once **Energy levels** is turned on
there. The level isn't task content, so it's stored unencrypted, like the
priority.

### This Evening

**This Evening** is a group at the end of Today for what you'll do once the
day's work is done, as in OpenTodo. Press `E` to put a task there, and `E`
again to take it out.

- The task keeps its date and time. A task due today moves to This Evening
  right away; one due another day goes there on that day, and shows
  `☾ evening` under its title until then.
- An **overdue** task moves to today first, as `T` would move it, so it's
  in this evening's group. A [repeating task](#repeating-tasks) then
  repeats from today.
- A task with no date waits for one: `T` or `s` gives it a day.
- `ctrl+z` puts it back as it was, date and all.
- **In quick-add**, `tonight` or `this evening` makes a task due today and
  puts it in This Evening. A time still sets the due time
  (`Call Ana tonight at 8pm`), and with a date it's that day's evening
  (`Movie night fri this evening`). The same words work when
  [editing](#editing-a-task).

### Someday

**Someday** holds the ideas and maybes you don't want to see every day, as
in OpenTodo. Press `n` to park a task there, and `n` again to bring it back.

- Parking takes away the task's due date and This Evening, as OpenTodo
  does, so it leaves Today, Upcoming and the Inbox. `ctrl+z` puts them back.
- A [repeating task](#repeating-tasks) needs a date, so parking it also ends
  its repeat, as in OpenTodo. `ctrl+z` brings that back too.
- `g o` lists your parked tasks. Elsewhere, a parked task shows `◌ someday`
  under its title wherever it's still listed, such as in a
  [search](#searching), and its details say so.
- Bringing it back leaves it with no date: `t`, `T` or `s` gives it one.

### Duplicating a task

Press `D` to copy the selected task, as `Shift+D` does in OpenTodo. The copy
goes right after it, in the same project, section and parent, and is
selected.

- It has the same title, notes, dates, priority, labels, estimate and
  repeat.
- Its open subtasks are copied with it, at every level. Completed subtasks,
  comments, reminders and the assignee aren't.
- On an **encrypted** account, the copy's title and notes are encrypted on
  your computer, like any other.
- `ctrl+z` moves the copies to the Trash.

### Settings and themes

Press `g` then `s` (or `,`) for the settings. Choose a setting with `↑` `↓`,
change it with `enter`, and close with `esc`. A change applies at once and
is saved to your [config file](#configuration), keeping the file's other
lines and comments.

#### Focus timer

**Focus timer** opens the settings of the [focus timer](#focus-timer). They're
kept in OpenTodo, not in the config file. `enter` changes a setting, or asks
for a number.

#### Ask Claude

**Ask Claude** turns [asking Claude](#asking-claude) on or off with `enter`.
It's also `assistant` in the config file.

**Claude model** is the model that answers: `opus`, `sonnet`, `haiku` or
`fable`, each the newest of its kind, or a full name you type, such as
`claude-opus-5-6`. **Claude effort** is how much it thinks first, from `low`
to `max`: more can make a better plan, but takes longer and uses more of
your Claude plan.

`enter` opens the list, and the next question uses your choice. Both start
as `default`: what Claude Code uses when nothing is set. The model and effort
in your own Claude Code settings don't count here, because otclip runs
`claude` without those settings. In the config file, they're
`assistant_model` and `assistant_effort`.

#### Accessibility

A task's priority is normally a circle in a color. With **Accessibility** on,
`p1`, `p2`, `p3` or `p4` stands there instead, still in its color, so you
don't need the colors to tell priorities apart:

```
  p1  Pay rent
  p2  Email Sam about the offsite
  p4  Buy milk
```

`enter` turns it on or off, and the list behind the settings shows it at
once. It's also `accessibility` in the config file. Is something else in
otclip shown by color alone?
[Open an issue](https://github.com/jessejcollins/opentodo-cli-plus/issues).

#### Self-update

**Self-update** is on unless you turn it off: when a new release is out,
otclip [offers to install it](#staying-up-to-date). Off, it only says the
release is out, at the bottom of the screen and in the header, and installs
nothing until you run `otclip update`. `enter` turns it on or off. Turned on
while a new release is out, the offer comes once you close the settings. It's
also `self_update` in the config file.

#### Custom shortcuts

Choose **Shortcuts** in the settings to give any of them another key, for
example when your terminal keeps `F2` for itself:

1. Find the shortcut: type part of its name (`edit`), or its key (`F2`).
2. Press `enter`, then the key you want. `+` adds a key and keeps the ones it
   has.
3. If another shortcut has that key, otclip says which, and `enter` takes it.
   That shortcut then needs a new key, or has none.

`ctrl+r` gives the selected shortcut its own key back. The bar, the `?` list
and otclip's messages show the keys you chose.

Some keys stay as they are: `esc`, `1` to `4`, `p`, `g` and the letters after
it, `r` in the Trash, and the keys inside a question or a list, such as
`enter` and `↑` `↓`. Quitting always keeps at least one key: give it another
before you use `Q` for something else.

In the [config file](#configuration), your shortcuts are the `[keys]` table,
which you can also write yourself:

```toml
[keys]
edit = "ctrl+e"            # instead of F2
new = ["q", "insert"]      # two keys
duplicate = []             # no key
```

A key is a character (`e`, `E`, `?`), a name (`f1` to `f24`, `enter`, `tab`,
`space`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdown`,
`insert`, `delete`, `backspace`), or either with `ctrl+`, `alt+` or `shift+`
before it. Not every terminal sends every combination: if a key does nothing
in the settings screen, your terminal keeps it. The shortcuts' names:

`complete`, `tomorrow`, `today`, `skip`, `stop_repeat`, `reopen_subtasks`,
`focus`, `evening`, `someday`, `schedule`, `project`, `labels`, `new`,
`add_subtask`, `edit`, `notes`, `estimate`, `deadline`, `energy`, `duplicate`,
`delete`, `undo`, `redo`, `down`, `up`, `top`, `bottom`, `page_down`,
`page_up`, `subtasks`, `back`, `mark`, `mark_down`, `mark_up`, `mark_all`,
`next_list`, `previous_list`, `search`, `focus_timer`, `ask`, `details`,
`compact`, `refresh`, `settings`, `help`, `quit`.

#### Theme

`enter` lists the themes, and the whole screen previews each one as you move
through them. Type to narrow the list, `enter` to keep the selected theme, or
`esc` to go back to the one you had.

| Theme                              | In the config file                     | Palette by         |
| ---------------------------------- | -------------------------------------- | ------------------ |
| Terminal (the default)             | `terminal`                             | your terminal      |
| Catppuccin Mocha, Catppuccin Latte | `catppuccin-mocha`, `catppuccin-latte` | Catppuccin         |
| Dracula                            | `dracula`                              | Dracula Theme      |
| Gruvbox Dark, Gruvbox Light        | `gruvbox-dark`, `gruvbox-light`        | Pavel Pertsev      |
| Nord                               | `nord`                                 | Sven Greb          |
| One Dark, One Light                | `one-dark`, `one-light`                | GitHub Inc. (Atom) |
| Rosé Pine, Rosé Pine Dawn          | `rose-pine`, `rose-pine-dawn`          | Rosé Pine          |
| Solarized Dark, Solarized Light    | `solarized-dark`, `solarized-light`    | Ethan Schoonover   |
| Tokyo Night, Tokyo Night Light     | `tokyo-night`, `tokyo-night-light`     | Enkia              |

![Choosing a theme in otclip: the list of themes under the Today view, with One Light selected and the whole screen previewing it](docs/themes.png)

- **Terminal** uses your terminal's own colors, so it follows your light or
  dark scheme. Its keycaps use [Dracula](https://draculatheme.com)'s colors.
- **The other themes** are the fourteen editor palettes in OpenTodo's theme
  catalog. They set the background and text color too, so otclip looks the
  same in any terminal, and give your terminal its own colors back when you
  quit. They need 24-bit color; with fewer colors, otclip uses the nearest
  ones it has.
- OpenTodo's own two themes, OpenTodo Light and OpenTodo Dark, aren't
  included.
- The theme is otclip's alone: it doesn't read or change your theme in
  OpenTodo.

---

## Using otclip from the shell

| Command                    | What it does                                                             |
| -------------------------- | ------------------------------------------------------------------------ |
| `otclip`                   | open otclip on Today, with the Inbox and Upcoming a `tab` away           |
| `otclip add TASK…`         | [add a task](#add-a-task-otclip-add) and end                             |
| `otclip today`             | [print](#print-a-list-otclip-today-inbox-upcoming) today's tasks and end |
| `otclip inbox`             | print the Inbox                                                          |
| `otclip upcoming`          | print the days ahead                                                     |
| `otclip init`              | set the server and token, check the connection, unlock encryption        |
| `otclip unlock`            | unlock an encrypted account on this computer (asks for the passphrase)   |
| `otclip unlock --recovery` | unlock with your recovery key instead                                    |
| `otclip lock`              | delete the stored encryption key                                         |
| `otclip status`            | show the config file, server, account, token, encryption and version     |
| `otclip demo`              | [try otclip](#try-the-demo) on a made-up account                         |
| `otclip update`            | install the newest release, after asking (`--yes` doesn't ask)           |
| `otclip version`           | print the version                                                        |

Every command accepts `--config FILE` to use another config file. Put it
before the command: `otclip --config FILE status`.

### Add a task: `otclip add`

`otclip add` adds a task and ends, for when a thought shouldn't cost you your
place: from a shell, a script, or a launcher's keyboard shortcut.

```sh
otclip add "Call mom tomorrow 4pm p1 #Family"
# Added “Call mom” · Tomorrow · Thu Dec 3 at 16:00 · #Family
otclip add Buy stamps
# Added “Buy stamps” · the Inbox
```

- The words are read as in [quick-add](#adding-tasks): a date and time, a
  deadline (`by fri`), `p1`…`p4`, `#project`, `@label`, `~deep`, `+30m` and
  `every …`. With no date and no project, the task goes to the Inbox.
- **Quote the task if it has a `#` or `@`.** Shells read those characters
  themselves, so `otclip add Call mom #Family` would lose the project.
- **Several tasks at once**: with nothing after `add`, otclip reads one task
  per line from its input: `pbpaste | otclip add`, or
  `otclip add < tasks.txt`.
- On an [encrypted account](#end-to-end-encryption), the title is encrypted
  on your computer, so unlock the account here first (`otclip unlock`).
  OpenTodo's own `ot add` can't do this: the server refuses a plaintext
  title for an encrypted account.
- It prints where each task went, and exits with an error if one couldn't be
  added.

### Print a list: `otclip today`, `inbox`, `upcoming`

These print what the list of the same name shows in otclip, and end: for a
quick look, a terminal greeting, a status bar or a script.

```text
$ otclip today
Overdue  1
  ○ Pay rent  Nov 30  #Home  p1

Today · Wed Dec 2  4
  ○ Standup notes  09:30  ↻  #Work
  ○ Email Sam about the offsite  #Work  p2  ⚑ due today
  ○ Water the plants  ↻  @errands
  ○ Buy milk  @errands  ◷ 15m

This Evening  1
  ○ Read chapter 3
```

- Each group has its title and count, then one task per line: title, day
  (when the group doesn't say it), time, `↻` for a repeat, project, labels,
  priority (`p1` to `p3`), deadline, estimate and energy. Subtasks are
  indented under their parent.
- `otclip today` starts with [today's focus](#todays-focus), as the screen
  does. `otclip upcoming` prints only its own days.
- An empty list says so (`Nothing due today.`).
- **For scripts**, `--json` prints the same tasks as a JSON array with
  `group`, `id`, `title`, `due`, `time`, `deadline`, `project` and `labels`
  (by name), `priority`, `estimate_minutes`, `energy`, `recurrence`,
  `parent_id` and `evening`. For example, `otclip today --json | jq length`
  counts today's tasks.
- On an [encrypted account](#end-to-end-encryption), the titles are
  decrypted on your computer, so unlock the account here first
  (`otclip unlock`). OpenTodo's own `ot today` shows such titles as
  ciphertext.

---

## Configuration

`otclip init` writes the config file for you, in your user config folder:

| System  | Path                                               |
| ------- | -------------------------------------------------- |
| Linux   | `~/.config/otclip/config.toml`                     |
| macOS   | `~/Library/Application Support/otclip/config.toml` |
| Windows | `%AppData%\otclip\config.toml`                     |

[config.example.toml](config.example.toml) is a commented example. All the
options:

| Option             | Default  | What it does                                                          |
| ------------------ | -------- | --------------------------------------------------------------------- |
| `server`           | none     | your OpenTodo server, e.g. `"https://todo.example.com"`               |
| `token_command`    | none     | a command that prints the API token                                   |
| `token`            | none     | the API token itself (keep the file `chmod 600`)                      |
| `upcoming_days`    | `14`     | how many days ahead Upcoming looks                                    |
| `refresh_interval` | `"2m"`   | how often to refresh, e.g. `"30s"` or `"5m"`; `"0"` turns it off      |
| `quick_add`        | `"auto"` | `"auto"`, `"server"` or `"local"` (see [Adding tasks](#adding-tasks)) |
| `week_start`       | `"mon"`  | first day of the week in saved views: `"mon"`, `"sun"`, `"sat"`       |
| `update_check`     | `true`   | look for a newer otclip at startup and in `?`; `false` turns it off   |
| `self_update`      | `true`   | offer to [install a newer otclip](#self-update); `false` only says so |
| `theme`            | none     | a [theme](#theme), such as `"tokyo-night"`                            |
| `accessibility`    | `false`  | `true` shows [priorities as `p1` to `p4`](#accessibility)             |
| `assistant`        | `"off"`  | `"claude"` lets `I` [send your open tasks to Claude](#asking-claude)  |
| `assistant_model`  | none     | [the Claude model](#ask-claude) to ask, such as `"sonnet"`            |
| `assistant_effort` | none     | how much it thinks: `"low"`, `"medium"`, `"high"`, `"xhigh"`, `"max"` |
| `[keys]`           | none     | a table of [your own shortcuts](#custom-shortcuts), last in the file  |

Environment variables win over the file:

| Variable          | What it sets                                          |
| ----------------- | ----------------------------------------------------- |
| `OPENTODO_SERVER` | the server address                                    |
| `OPENTODO_TOKEN`  | the API token (wins over `token` and `token_command`) |
| `OTCLIP_CONFIG`   | the config file to use                                |

Next to the config file, otclip keeps two folders, with one file per server,
readable only by you:

- `keys/` holds your account key, on an encrypted account (see
  [End-to-end encryption](#end-to-end-encryption)).
- `devices/` holds this computer's device id and clock, for changes that go
  through OpenTodo's sync protocol ([today's focus](#todays-focus) and the
  [focus timer](#focus-timer)). A second file, ending in `.timer.json`, holds
  the timer's session and settings as last read. They aren't secrets;
  deleting the files just makes otclip count as a new device.

### Where your token comes from

otclip looks for the API token in this order, and uses the first it finds:

1. **`OPENTODO_TOKEN`** in the environment. Nothing is stored. Handy for a
   one-off run: `OPENTODO_TOKEN=ot_… otclip`.
2. **`token_command`**: a command, run with `sh -c` (`cmd /C` on Windows),
   whose first line of output is the token. For example:

   ```sh
   pass show opentodo/token                         # pass
   op read "op://Personal/OpenTodo/token"           # 1Password CLI
   security find-generic-password -s opentodo -w    # macOS Keychain
   secret-tool lookup service opentodo              # GNOME Keyring
   ```

3. **`token`** in the config file. otclip makes the file readable only by
   you, and warns you if that ever changes.

`token_command` runs as you, so otclip won't run it from a config file that
anyone else can change, and warns you when your group can.

This repository never contains a server address or token, and its
`.gitignore` keeps config and key files out.

---

## End-to-end encryption

OpenTodo can encrypt your task content so the server only ever stores
ciphertext. otclip fully supports this.

### Unlocking

The first time you run otclip (or `otclip init`, or `otclip unlock`) on an
encrypted account, it asks for your **encryption passphrase**: the one you
set in OpenTodo, not your login password. otclip then:

1. fetches your wrapped key record from the server;
2. derives a key from the passphrase on your computer (PBKDF2-SHA-256, at
   least 600,000 iterations) and unwraps your account key with it (AES-KW);
3. stores the account key in an owner-only file in the `keys` folder next to
   the config file, the same approach as OpenTodo's official `ot` CLI.

Your passphrase is never stored or sent anywhere. If you've lost it, use
`otclip unlock --recovery` with your recovery key.

### What gets encrypted

- **Read**: task titles and notes, the names of projects, labels and
  sections, and the names and queries of saved views are decrypted on your
  computer (AES-256-GCM; both `enc:v1` and `enc:v2` values).
- **Written**: titles, notes and new label names are encrypted before they're
  sent. A new task is created first and its title is then written encrypted
  for its id, so the server never sees it in plaintext.
- **Quick-add** lines are read on your computer (see
  [Adding tasks](#adding-tasks)).
- Tasks in projects someone else shares with you stay in plaintext, as in
  OpenTodo.
- If you turn on [asking Claude](#asking-claude), the titles of your open
  tasks go to Anthropic unencrypted each time you ask.

### Locking and changes

- `otclip lock` deletes the stored key.
- If you change your passphrase in OpenTodo, the stored key keeps working,
  but `otclip status` reports it as stale: run `otclip unlock` to refresh it.
- If encryption is turned off and on again, run `otclip unlock` again.

### Safety checks

otclip refuses a key record with fewer than 600,000 or more than 10,000,000
iterations, or one older than the record it was unlocked from. A value it
can't decrypt shows as `[Cannot decrypt]`.

**Text from the server.** Titles, notes and names come from the server, and
in a shared project, from other people. Before showing or printing them,
otclip removes:

- the control characters a terminal would obey: escape sequences that could
  rewrite the screen, change the window title or write to your clipboard;
- the invisible characters that can reverse how text reads.

Titles and names are kept to one line.

**Plain http.** otclip warns you when the server's address is `http://` to
another computer, since your API token would cross the network unencrypted.
It never follows a redirect from `https://` to `http://`.

---

## Troubleshooting

Start with `otclip status`. It shows the config file in use, the server,
your account, the token's access level, whether encryption is off, locked,
unlocked or stale, and whether a newer otclip is out.

| You see                                           | What to do                                                                     |
| ------------------------------------------------- | ------------------------------------------------------------------------------ |
| `no server configured`                            | run `otclip init`, or set `OPENTODO_SERVER`                                    |
| `no API token`                                    | run `otclip init`, set `OPENTODO_TOKEN`, or set `token_command`                |
| `… rejected the API token`                        | the token was revoked or mistyped: create a new one and run `otclip init`      |
| `token_command failed`                            | run the command yourself to see its error (is your password manager unlocked?) |
| changes fail with `insufficient_scope`            | the token is read-only: create a **Full** token                                |
| `changing today's focus needs … Full access`      | the token is read-only or limited: create a **Full** token for the account     |
| `today's focus was changed on another device …`   | another device changed it at the same moment: press `ctrl+r` and try again     |
| `the focus timer needs …`                         | create a **Full** token for the whole account, or update your OpenTodo server  |
| `… time isn't being logged`                       | OpenTodo refused the time entry; the timer itself runs as usual                |
| `the session changed on another device`           | nothing: the screen now shows the session as it is, so press your key again if you still want to |
| `this account uses end-to-end encryption`         | run `otclip unlock` in a terminal                                              |
| `… could not be decrypted`, or `[Cannot decrypt]` | encryption was reset elsewhere: run `otclip lock`, then `otclip unlock`        |
| `Claude Code isn't installed here`                | install [Claude Code](https://claude.com/claude-code), and check that `claude` runs in the same terminal |
| `Claude answered: …` about signing in or limits   | run `claude` in a terminal and follow what it says                             |
| `this Claude Code is too old for otclip`          | run `claude update`                                                            |
| `Couldn't load your saved views`                  | your server may be older than saved views; your tasks still load              |
| `… is readable by others; run: chmod 600 …`       | run the `chmod` shown: the file holds your token or key                        |
| `… is plain http: your API token is sent unencrypted` | use an `https://` address; plain http is only safe to a server on this computer |
| `the server redirected to …, which isn't https`   | the server sent otclip to plain http; fix the server, or use the address it should be |
| `not running token_command: anyone can change …`  | run the `chmod` shown, so only you can change the config file and its folder   |
| boxes or `?` instead of `○ ◔ ◑ ● ↻ ⚑ ◷ ↳ ≡`       | use a terminal font with Unicode symbols                                       |

---

## Development

### Running it locally

```sh
go test ./...                                     # all tests
go run ./internal/fakeserver/cmd -passphrase pw   # an in-memory OpenTodo
# paste the export line it prints into another terminal, then:
go run ./cmd/otclip
```

### Project layout

| Path                  | What's there                                                    |
| --------------------- | --------------------------------------------------------------- |
| `cmd/otclip`          | the command: `init`, `add`, `today`, `demo`, … and the UI       |
| `internal/api`        | the OpenTodo REST client (`/api/v1`)                            |
| `internal/store`      | loads and decrypts data, encrypts what is written               |
| `internal/e2ee`       | OpenTodo's encryption: key unwrapping, `enc:v1`/`enc:v2` values |
| `internal/agenda`     | builds the views, search and subtask nesting; date parsing      |
| `internal/filter`     | OpenTodo's filter language, for the queries of saved views      |
| `internal/quickadd`   | the built-in quick-add parser                                   |
| `internal/tui`        | the Bubble Tea interface                                        |
| `internal/assist`     | asks Claude Code for a plan, and checks its answer              |
| `internal/safetext`   | removes control characters from the server's text               |
| `internal/config`     | the config file, environment variables and token sources        |
| `internal/timer`      | the focus timer's rules, as in OpenTodo's app                   |
| `internal/session`    | the focus session: shared with other devices, and logged        |
| `internal/pushsync`   | OpenTodo's sync protocol, for today's focus and the focus timer |
| `internal/update`     | asks GitHub for a newer release, downloads and installs it      |
| `internal/fakeserver` | an in-memory OpenTodo for the tests and the demo                |
| `tools/winicon`       | makes the Windows programs' icon from `docs/icon.svg`           |

### The Windows icon

`otclip.exe` shows `docs/icon.svg` as its icon. Windows programs carry their
icon inside them, so `cmd/otclip` has it drawn at each size Windows uses, in
`rsrc_windows_amd64.syso` and `rsrc_windows_arm64.syso`. `go build` adds these
to Windows builds only. After changing the icon, make them again:

```sh
cd tools/winicon && go run .
```

`go run . -preview <folder>` also writes each size as a PNG, to look at.
`tools/winicon` is a Go module of its own, so otclip doesn't depend on the
libraries it uses.

### Tests

The interface tests drive the real Bubble Tea model with key presses against
the fake server, encrypted and not, and check that no plaintext reaches it.
The encryption code is checked against the RFC 3394 key-wrap vector and
OpenTodo's published interoperability vectors.

When you change behavior, keys, commands or options, update this README in
the same change.

### Releases

To release, raise `version` in [cmd/otclip/version.go](cmd/otclip/version.go)
in a pull request of its own. When it merges, the release workflow
([.github/workflows/release.yml](.github/workflows/release.yml)) runs the
tests, builds otclip for Linux, macOS and Windows, tags `vX.Y.Z`, and
publishes a GitHub release with the programs and `checksums.txt`. A merge
that doesn't change the version releases nothing.

`scripts/release-notes.sh` writes the release's notes: the release pull
request's description (a summary of what's new, written for users), a
download table, and the pull requests merged since the last release.

---

## Credits and license

otclip is built with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss).

The themes' palettes are the work of their authors, each published under the
MIT license: [Catppuccin](https://github.com/catppuccin/catppuccin),
[Dracula](https://github.com/dracula/dracula-theme),
[Gruvbox](https://github.com/morhetz/gruvbox),
[Nord](https://github.com/nordtheme/nord), Atom's
[One Dark](https://github.com/atom/one-dark-syntax) and
[One Light](https://github.com/atom/one-light-syntax),
[Rosé Pine](https://github.com/rose-pine/rose-pine-theme),
[Solarized](https://github.com/altercation/solarized) and
[Tokyo Night](https://github.com/enkia/tokyo-night-vscode-theme). otclip isn't
affiliated with these projects.

otclip is an independent project and isn't affiliated with OpenTodo.

Released under the [MIT License](LICENSE).
