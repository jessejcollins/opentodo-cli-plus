# otclip: OpenTodo CLI Plus

OpenTodo in your terminal. otclip is a fast, keyboard-driven terminal client
for [OpenTodo](https://open-todo.app), the self-hosted task manager. It is
built for the daily loop: work through **Today**, push things to tomorrow,
skip a repeat, pull something forward from **Upcoming**, and capture new tasks
without touching the mouse.

![otclip's Today view: Overdue, today's tasks and This Evening, with the selected task highlighted and the shortcut bar at the bottom](docs/today.svg)

- **Today and Upcoming views** grouped by day, with overdue tasks first.
- **Inbox**: the tasks with no project and no date yet, waiting to be sorted.
- **Today's focus**: pick up to three tasks with `f`; they head Today and
  Upcoming, and Today on every device, as in OpenTodo.
- **One-key actions**: complete, move to tomorrow or today, skip a repeat, move
  to any date or another project, set priority, rename and delete, all with
  **undo**.
- **Search** with `/`: find any open task by name, by label (`@errands`) or
  by project (`#Christmas`), even one in neither view, and act on it with the
  usual keys.
- **Saved views**: open the views you saved in OpenTodo with `V`, grouped and
  ordered the way you set them up there.
- **Labels**: add a label to a task or take one off with `l`, and create new
  ones as you go.
- **Notes**: write or edit a task's notes with `N`.
- **Energy**: mark a task as deep, medium or low energy with `Y`.
- **Estimates**: say how long a task should take with `e`.
- **Deadlines**: say which day a task must be done by with `d`.
- **This Evening**: keep a task for later in the day with `E`.
- **Subtasks**: listed under their parent with its progress (`◑ 2/4`), added
  with `A`, and completed or deleted along with their parent, as in OpenTodo.
  `→` opens a task's subtasks to work on them one by one, and `←` goes back.
- **Quick-add** in the same language as OpenTodo's
  (`Call mom tomorrow 4pm p1 #Family`), with a live preview, and from the
  shell with `otclip add`.
- **End-to-end encryption**: otclip decrypts and encrypts on your machine and
  never sends plaintext content to the server.
- **Themes**: Tokyo Night, Dracula, Catppuccin, Nord and the other palettes
  OpenTodo ships, chosen in the settings (`,`).
- **No secrets in the repository**: the token comes from your password
  manager, an environment variable or a private file.
- **Tells you when a newer version is out**, at startup.
- **A demo**: `otclip demo` opens otclip on a made-up account, with no
  server and nothing to set up.
- **Prints a list** for scripts and status bars: `otclip today`, `inbox` and
  `upcoming`, as text or JSON.

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Try it first: `otclip demo`](#try-it-first-otclip-demo)
- [Set up with `otclip init`](#set-up-with-otclip-init)
- [Using otclip](#using-otclip)
- [Commands](#commands)
- [Configuration](#configuration)
- [End-to-end encryption](#end-to-end-encryption)
- [Troubleshooting](#troubleshooting)
- [Development](#development)

## Requirements

- An OpenTodo server (otclip is developed against OpenTodo v1.15) and an
  account on it.
- An API token for that account (see [Set up](#set-up-with-otclip-init)).
- Nothing else to install if you [download otclip](#download-a-ready-made-program).
  To build it from source instead: Go 1.26 or later.
- A terminal with Unicode symbols and colour. Most of otclip uses your
  terminal's own palette, so it follows your light or dark theme; the
  keycaps and labels use Dracula colours, which look best with true colour
  (Windows Terminal, iTerm2, kitty, GNOME Terminal and most others) and are
  approximated elsewhere.

## Install

### Download a ready-made program

Each [release](https://github.com/jessejcollins/opentodo-cli-plus/releases)
has otclip ready to run, so you don't need Go or a build. Pick the file for
your system:

| System                  | File                       |
| ----------------------- | -------------------------- |
| Linux, x86-64           | `otclip-linux-amd64`       |
| Linux, ARM 64-bit (Pi…) | `otclip-linux-arm64`       |
| macOS, Apple silicon    | `otclip-darwin-arm64`      |
| macOS, Intel            | `otclip-darwin-amd64`      |
| Windows, x86-64         | `otclip-windows-amd64.exe` |
| Windows, ARM            | `otclip-windows-arm64.exe` |

On **Linux or macOS**, set `FILE` to the file for your system, then download
it, check it against the release's `checksums.txt`, and install it as
`otclip` in `~/.local/bin` (make sure that folder is on your `PATH`, or use
`/usr/local/bin`):

```sh
FILE=otclip-linux-amd64
URL=https://github.com/jessejcollins/opentodo-cli-plus/releases/latest/download
curl -fL -O "$URL/$FILE" -O "$URL/checksums.txt"
grep " $FILE\$" checksums.txt | sha256sum -c    # macOS: | shasum -a 256 -c
chmod +x "$FILE" && mkdir -p ~/.local/bin && mv "$FILE" ~/.local/bin/otclip
otclip version
```

The check prints the file name and `OK`; if it prints anything else, don't
use the file. On macOS, a file downloaded with a browser instead of `curl` is
blocked the first time ("cannot be verified"); clear that with
`xattr -d com.apple.quarantine otclip`.

On **Windows**, download the `.exe`, rename it to `otclip.exe`, and put it in
a folder on your `PATH`. Run it in Windows Terminal. Windows may warn about an
unrecognised app the first time; choose **More info → Run anyway**.

You can also **double-click** `otclip.exe` in Explorer, or start it from a
shortcut. Windows opens a window for it, and closes that window when otclip
ends, so otclip takes care that you can read what it says first:

- If it isn't set up yet, it says so and offers to set it up there and then
  (the questions of [`otclip init`](#2-run-otclip-init)), and opens your
  tasks when that is done.
- If it can't start, or you run a command such as `otclip status` from a
  shortcut, the window stays open until you press Enter.
- Leaving your tasks with `q` closes the window.

A program started from Explorer doesn't run your shell's profile. If otclip
reads its token from `OPENTODO_TOKEN`, set that variable for your Windows
account (**Edit environment variables for your account** in the Start menu),
not only in PowerShell's profile. The same goes for a `token_command` that
needs something only your profile puts on the `PATH`.

To update, install the new release the same way. Your settings and stored
encryption key are kept.

### Knowing when to update

Each time it starts, otclip asks GitHub for its latest release, in the
background. When that is newer than the one you run:

- a line at the bottom says so once, with the version and where to get it;
- `↑ 0.0.6 available` stays at the right of the header;
- `?` shows the notice under otclip's version, and `otclip status` prints it.

otclip never downloads or installs anything itself. The check is one request
to GitHub's public record of this project's releases. It carries otclip's
name and version, and nothing about you, your server or your tasks. If it
fails, when you are offline for example, otclip says nothing and works as
usual. To turn it off, set `update_check = false` in the
[configuration](#configuration).

### Build from source

With Go 1.26 or later:

```sh
go install github.com/jessejcollins/opentodo-cli-plus/cmd/otclip@latest
```

This puts `otclip` in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure that
directory is on your `PATH`.

Or build from a clone:

```sh
git clone https://github.com/jessejcollins/opentodo-cli-plus.git
cd opentodo-cli-plus
go build -o otclip ./cmd/otclip
```

> If your shell says `go: command not found`, Go isn't installed or isn't on
> your `PATH`. Install it from [go.dev/dl](https://go.dev/dl/). Distribution
> packages such as Ubuntu's `golang-go` are often too old.

## Try it first: `otclip demo`

```sh
otclip demo
```

opens otclip on a made-up account that lives inside the program: a fortnight
of tasks, with something in the Inbox, Today and Upcoming, a focus for the
day, projects, labels, subtasks, repeating tasks, notes and saved views.
Every key works, so you can try anything.

- The demo reads no config file, contacts no server and saves nothing. What
  you change is gone when you quit, and your own OpenTodo is never touched,
  set up or not.
- The header shows `demo` where your server's name would be.
- A theme chosen in the settings (`,`) lasts until you quit.

| Option              | What it does                                                    |
| ------------------- | --------------------------------------------------------------- |
| `--theme ID`        | start in a [theme](#settings-and-themes), such as `tokyo-night` |
| `--date YYYY-MM-DD` | the day it is, instead of today                                 |
| `--encrypted`       | make the account end-to-end encrypted: the header shows 🔒      |

The demo is also how to take **pictures of otclip** without showing your own
tasks. With `--date` the lists read the same whenever you take them:

```sh
otclip demo --date 2026-12-06 --theme dracula
```

## Set up with `otclip init`

### 1. Create an API token

In OpenTodo's web app, open **Settings → Integrations → API tokens → New token**.
Give it a name (for example `otclip on laptop`) and the access level **Full**.
A **Read** token can browse, but every change will be refused. Copy the token
(it starts with `ot_`); OpenTodo shows it only once.

### 2. Run `otclip init`

`init` asks three things, checks the connection, and unlocks encryption if your
account uses it:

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

- **Server address**: `https://` is added if you leave it out.
- **Where the token comes from**: pick whichever suits you (see
  [Token sources](#token-sources)). Option 1 is the simplest. Option 2 keeps
  the token in your password manager. Option 3 stores nothing and reads
  `OPENTODO_TOKEN` every time otclip starts.
- **Encryption**: the passphrase step only appears if your account uses
  end-to-end encryption.

Run `otclip init` again at any time to change the server or token. Your
current values are offered as defaults.

### 3. Start

```sh
otclip
```

`otclip status` prints what otclip is connected to, which is handy when
something isn't working.

## Using otclip

### The screen

- The **header** shows the three lists, Inbox, Today and Upcoming, with
  their task counts; otclip opens on Today. After them come the
  [saved view](#saved-views) or search that is open, a spinner while otclip
  talks to the server, 🔒 when encryption is on, and your server.
- Each **task** shows its title on the first line. At the right are a repeat
  marker (`↻` for a repeating task, `↻¹` for
  [one occurrence on its own](#repeating-tasks)), how overdue it is (`Dec 3`)
  and its time (`09:30`). The second line has the project (`#Work` in blue, or `Inbox`),
  labels (`@errands` in pink), the [deadline](#deadlines) (`⚑ due today`, red once it has
  come), the estimate (`◷ 15m`), its [energy](#energy) (`↯ deep`),
  `☾ evening` for a task in [This Evening](#this-evening) outside that group,
  for a task with [subtasks](#subtasks) how many are done (`◔ 1/3`), and `≡`
  when it has [notes](#notes).
- A **subtask** listed in the same group as its parent is indented under it.
  Listed anywhere else, it names its parent (`↳ Plan the trip`).
- The **selected task** has a bar at its left and a slightly different
  background, darker or lighter to suit your terminal's theme.
- The circle's colour is the **priority**: red p1, yellow p2, blue p3, grey p4.
- A task you change shows **what is happening to it** while otclip saves it,
  then the list is drawn again with the task where it now belongs. A task
  leaving its place shows it for a moment, even when the server answers at
  once:
  - **complete** (`c`): `✓`, and the title struck through;
  - **move** to a day, a project or This Evening, or **skip** (`t`, `T`,
    `m`, `p`, `s`, `E`, or `F2` with a date or `#project`): the title dims,
    and `>`, then `>>`, then `>>>` point to where it goes (`>>> Tomorrow`),
    a quarter of a second each;
  - **delete** (`D`): a red `✗`, and the title struck through in red;
  - a **change in place** (priority, labels, notes, estimate, energy,
    deadline, title): the title stays, and the new value (`p2`,
    `+ @errands`) shows at the right;
  - **reopen** a completed subtask: an open circle again, and the title no
    longer struck through.
- The **bar** at the bottom shows each key as a coloured keycap, using the
  [Dracula](https://draculatheme.com) palette, or your
  [theme](#settings-and-themes)'s: green to complete, orange for
  tomorrow, yellow for today and focus, pink to skip, cyan to move or edit,
  purple for a new task and red to delete. It shows only the shortcuts that
  apply to the selected task, as many as fit the width. `s` appears only for
  repeating tasks, `T` disappears when a task is already due today, `t` when
  it's already due tomorrow, `u` appears once there is something to undo, and
  `f` reads `unfocus` for a task in today's focus. Press `?` for every key,
  with otclip's version under them.
- Press `v` for a **compact view** with one line per task, and `v` again to go
  back.

### Keys

| Key                 | Action                                                         |
| ------------------- | -------------------------------------------------------------- |
| `c` or `x`          | complete, with its open subtasks (a repeating task moves on)   |
| `t`                 | move to tomorrow                                               |
| `T`                 | move to today                                                  |
| `s` or `K`          | skip this occurrence (repeating tasks only)                    |
| `f`                 | add to today's focus, or take it out (three at most)           |
| `E`                 | put in This Evening, or take it out ([more](#this-evening))    |
| `m`                 | move to a day, a time or both: `fri`, `+3`, `tomorrow 12pm`, … |
| `p`                 | move to another project (or the Inbox)                         |
| `l`                 | add or remove a label (see [Labels](#labels))                  |
| `n` or `a`          | new task (quick-add)                                           |
| `A`                 | add a subtask to the selected task                             |
| `→`                 | open the selected task's subtasks (see [Subtasks](#subtasks))  |
| `←` or `h`          | go back from the subtasks                                      |
| `F2`                | edit the title, and more in quick-add words ([more](#editing)) |
| `N`                 | write or edit the notes (see [Notes](#notes))                  |
| `Y`                 | set the energy it asks for (see [Energy](#energy))             |
| `e`                 | set how long it should take (see [Estimates](#estimates))      |
| `d`                 | set the day it must be done by (see [Deadlines](#deadlines))   |
| `1` `2` `3` `4`     | set the priority                                               |
| `D` or `delete`     | delete, with its subtasks (asks first; they go to the Trash)   |
| `u` or `ctrl+z`     | undo the last change (repeatable)                              |
| `enter` or `space`  | show or hide details: notes, project, labels, subtasks, repeat |
| `/`                 | search by name, `@label` or `#project` ([more](#searching))    |
| `V`                 | open a saved view (see [Saved views](#saved-views))            |
| `tab` / `shift+tab` | next / previous list: Inbox, Today, Upcoming                   |
| `j` `k` or `↓` `↑`  | move down and up                                               |
| `g` / `G`           | first / last task (also `home` / `end`)                        |
| `ctrl+d` / `ctrl+u` | half a page down / up (also `pgdn` / `pgup`)                   |
| `v`                 | compact or roomy view                                          |
| `r` or `ctrl+r`     | refresh now (otclip also refreshes every 2 minutes by default) |
| `,`                 | settings: choose a theme ([more](#settings-and-themes))        |
| `?`                 | all keys, and otclip's version                                 |
| `q`                 | quit                                                           |

Actions are **optimistic**. The task is marked at once (`✓ done`,
`→ Tomorrow`) and the selection moves to the next task, so `c c c` completes
three tasks in a row. A move that takes a task out of its section (from
Overdue to today, or to another day in Upcoming) also leaves the selection
where it was, on the next task. The list refreshes once the server has confirmed. If
something fails, the error shows in red at the bottom and the task is left as
it was. An undo that fails stays on the list, so `u` can try it again.

### The views

otclip opens on **Today**. `tab` goes to the list on the right and
`shift+tab` to the one on the left, round and round: Inbox, Today, Upcoming.

- **Inbox** lists the open tasks that have no project and no plan yet, as
  OpenTodo's Inbox does, in your manual order from OpenTodo. A due date, a
  start date, Someday or a week, month or quarter is a plan, and takes a task
  out; a deadline alone doesn't. So sorting a task is one key: `t` or `T`
  gives it a day, `m` a day and time, and `p` a project. `u` brings it back.
  - Subtasks stay under their parent and leave with it, whatever their own
    dates.
  - When your Inbox has sections in OpenTodo, the tasks are grouped by
    section, after those in none.
  - Each row says how long its task has waited (`added 3 days ago`), where
    the other lists show the project.
  - Its count is what is left to sort, subtasks included.
- **Today** lists open tasks due today or earlier, plus tasks whose deadline
  has come. [**Today's focus**](#todays-focus) comes first, then **Overdue**,
  today's tasks, and **This Evening**.
  Within a day, tasks sort by part of day (morning, unspecified, afternoon),
  then time, priority, and your manual order from OpenTodo.
- **Upcoming** also starts with **Today's focus**, then lists open tasks due
  in the next 14 days (`upcoming_days`), grouped by day. A repeating task
  appears once, on its next date. Its count is those days' tasks.

Completed and deleted tasks don't appear in any of them, and neither do
[kept subtasks](#subtasks). An undated task in a project is in none of the
three: [search](#searching) or a [saved view](#saved-views) finds it.

### Repeating tasks

otclip follows OpenTodo's rules, so the app and otclip agree:

- `c` completes the **current occurrence**; the series moves to its next date.
- `t`, `T` and `m` move the **whole series**, which then repeats from its new
  date: a weekly task moved from Saturday to Monday comes back every Monday. Its
  deadline and start move by as many days. `u` moves it back.
- A series can't move onto a day whose occurrence is already done, skipped or
  on its own (`↻¹`, below), as in OpenTodo: otclip says so and leaves the
  series where it is.
- `s` or `K` skips the occurrence. Skips don't count towards "for N times".
- `u` after a complete reopens that occurrence; after a skip it moves the
  series back.

An occurrence can also stand **on its own**, apart from its series: one that
was moved alone in OpenTodo's app, or a completed one you reopened with `u`.
It shows `↻¹` instead of `↻`, and its details say so (`this occurrence only,
moved from Fri Dec 4 · the series repeats every day`). `c`, `t`, `T` and `m`
act on that occurrence alone.

### Quick-add

Press `n` and type a task the way you would in OpenTodo:

```text
Call mom tomorrow 4pm p1 #Family @phone every week
```

A preview under the input shows the title and what was understood (date,
priority, project, labels, repeat rule) before you press `enter`. A task
added in **Today** without a date is due today. One added in the **Inbox**
or in **Upcoming** gets only what you type: with no date and no project it
goes to the Inbox, and the line at the bottom says where it went. A new task
that appears in the list you are in is selected, ready for the next key.

By default (`quick_add = "auto"`) otclip uses your server's own parser, which
knows the full grammar. On an **encrypted** account it uses
a built-in parser instead, because sending the line to the server would
reveal the title. The built-in parser understands:

| You type                                                                   | Meaning                                                                 |
| -------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `p1` … `p4`                                                                | priority                                                                |
| `~deep` `~medium` `~low`, or any start of them (`~d`, `~me`, `~L`)         | the energy the task asks for                                            |
| `+30` `+30m` `+45min` `+2h` `+1h30` `+1.5h`, and `45min` `2h`              | the estimate; `+30` is minutes (`+3d` and `+2w` are dates)              |
| `#project`                                                                 | an existing project: its name, or the start of one (`#trav`)            |
| `#Home/Docs`                                                               | the sub-project *Docs* of *Home*                                        |
| `@label`                                                                   | a label, created if it doesn't exist                                    |
| `every …`                                                                  | a repeat rule, to the end of the line                                   |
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

Set `quick_add` to `"server"` or `"local"` to choose yourself.

### Editing

`F2` opens the selected task's title for editing, and reads the line the way
quick-add does. So besides fixing the title, you can type what else should
change:

```text
Buy milk tomorrow p1 @errands #Home
```

- The line under the prompt shows the title and what was understood, once
  the line differs from the title. `enter` saves it all, and one `u` puts it
  all back.
- A date moves the task as `m` does: a day alone keeps its time of day, and
  a [repeating task](#repeating-tasks) moves as a whole. `by fri` sets the
  [deadline](#deadlines), `p1`…`p4` the priority, `~deep` the
  [energy](#energy), `+30m` the [estimate](#estimates), `every …` the repeat
  rule, and `#project` moves it with its subtasks, as `p` does.
- `@label` **adds** a label: the task keeps the ones it has. `l` takes one off.
- Delete the whole title and type only `fri`, `p2` or `#Work`, and the title
  stays as it was.
- Words that aren't quick-add stay in the title, as when adding: `Fix bug
  #123` keeps `#123` when there is no project of that name.

### Today's focus

Today's focus is OpenTodo's short list for the day: up to three tasks you
picked to do first. In otclip they head both **Today** and **Upcoming**, above
Overdue, under **Today's focus**, in the order you added them. The focus is
the same on every device: in otclip, in the app and in OpenTodo's other
clients.

- Press `f` on a task to add it, and `f` again to take it out. It works in
  both views, so you can pull a task from **Upcoming** into today's focus. A
  fourth task is refused until you take one out. `u` undoes the change.
- A task in the focus is listed only there, with its date when it isn't due
  today (`Dec 9`; `today` in Upcoming).
- The focus belongs to a day. Tomorrow it starts empty again, and completed
  tasks drop out of it.
- The focus is yours, even for tasks in shared projects; nobody else sees it.

How it's stored: OpenTodo keeps the focus on your personal "review" record,
which its REST API can't write, so otclip sends the change through OpenTodo's
[sync protocol](https://github.com/OpenTodoApp/OpenTodo/blob/main/docs/sync.md),
the way its Obsidian plugin does, and then reads it back to confirm it. That
needs an API token with **Full** access. The focus holds task ids only, which
OpenTodo never encrypts, so nothing about the tasks is sent.

Two things otclip doesn't know about your OpenTodo settings:

- **Day start.** If your day starts after midnight (for example at 04:00),
  otclip still starts the day at midnight, so between midnight and your day
  start the app and otclip disagree about which day's focus to show.
- **Bento.** With Bento, OpenTodo lists the focus by Large, Medium and Small
  slot. otclip lists it in the order the tasks were added. A task added from
  otclip gets a slot by its estimate in the app, as it would from an older
  version of the app.

### Subtasks

otclip shows and handles subtasks the way OpenTodo does, so the app and otclip
agree.

- **Listed**: a subtask appears in Today and Upcoming by its own date, like
  any task, and in the Inbox under its parent. When its parent is in the
  same group (the same day, say), it's indented under the parent; otherwise
  it names the parent (`↳ Plan the trip`). A task with subtasks shows how
  many of its direct
  subtasks are done, with a ring that fills up: `○ 0/3`, `◔ 1/3`, `◑ 2/3`,
  `● 3/3`.
- **Details**: `enter` on a task lists its subtasks, open ones first, and
  shows its parent if it has one.
- **Working on them**: `→` on a task with subtasks shows its
  subtasks in place of the list: open ones first, then the completed ones
  under **Done**. The header shows where you are (`› Plan the trip`). The
  usual keys act on the selected subtask: `c` completes it (or reopens one
  that's done), `t`, `T`, `m`, `s` and `f` work as anywhere else, and so do
  `F2`, `N`, `l`, `1`–`4`, `D` and `u`. `A` adds another subtask to the task shown. `n`
  and `p` belong to top-level tasks, so they do nothing here. `→` on a
  subtask that has its own subtasks goes a level deeper.
- **Going back**: `←` (or `h`) goes back a level, with the parent selected;
  `esc` goes all the way back to the list. `tab` and `/` leave the subtasks
  too, and switch view or search.
- **Adding**: `A` adds a subtask to the selected task, with the same
  quick-add language as `n`. The subtask goes in its parent's project (a
  `#project` you type is ignored, and otclip says so), and it has no date
  unless you type one, so an undated subtask shows only in its parent's
  progress and details.
- **Completing**: `c` on a task also completes its open subtasks, at every
  depth, unless you've turned off **Complete subtasks with parent** in
  OpenTodo's **Settings → General → Tasks**. `u` reopens everything that the
  `c` completed. Completing a repeating task moves it to its next date and
  leaves its subtasks alone.
- **The last subtask**: completing the last open subtask of a task offers to
  complete the parent too. Press `enter` to complete it, or any other key to
  keep it open.
- **Kept subtasks**: with **Complete subtasks with parent** turned off, a
  completed task's open subtasks are *kept*. Like OpenTodo, otclip leaves them
  out of its lists and counts; they still show in the parent's progress.
- **Deleting**: `D` on a task moves its subtasks to the Trash as well, and the
  question says how many. `u` brings them all back.
- **Moving** to another project takes the subtasks along (see
  [Moving to a project](#moving-to-a-project)). Moving to another date with `t`,
  `T` or `m` moves only the task.

### Searching

Press `/` and type part of a task's name. The list shows the open tasks that
match as you type: tasks in the Inbox, Today and Upcoming, and also undated
tasks in projects and tasks further ahead than Upcoming looks.

- Every word you type must appear in the name, in any order and case:
  `milk buy` finds "Buy oat milk".
- Names where your words start a word come first (`b` lists "Buy milk"
  before "Email about…"). Then dated tasks by date, overdue first, then
  undated ones. Each result shows its date at the right.
- `↑` `↓` choose a result while you type. `esc` cancels and puts you back
  where you were.
- A word that starts with `@` is a **label**: `@errands` lists every open task
  with that label, and `@errands milk` those of them with "milk" in the name.
  - While you type the label, the line below names the labels it stands for.
    A label is found from the start of its name (`@err`), in any case. Once
    you've typed a whole name, only that label counts: `@wait` doesn't also
    list `@waiting`.
  - For a label with a space in its name, type `-` or `_` for the space:
    `@waiting-for` finds "waiting for".
  - Two labels list the tasks that have both. `@` on its own lists every task
    that has a label.
- A word that starts with `#` is a **project**: `#Christmas` lists every open
  task of that project, subtasks and undated tasks included, and
  `#Christmas gift` those with "gift" in the name.
  - It follows the same rules as a label: the line below names the projects it
    stands for, a project is found from the start of its name (`#chr`), a
    whole name means only that project, and `-` or `_` stands for a space
    (`#home-repairs`).
  - `#inbox` lists the tasks that are in no project. `#` on its own lists
    every task that is in one. Archived projects aren't found by name.
  - It combines with a label: `#Christmas @errands` lists that project's
    tasks with that label.
- `enter` keeps the results, and every task key works on them: complete it,
  move it to today, add it to today's focus, and so on. `/` changes the
  search.
- `esc` closes the results and takes you to the selected task in the Inbox,
  Today or Upcoming, whichever lists it. A task in none of them puts you back
  where you were. `tab` closes the search and switches list.

The search runs on your machine over the tasks otclip has loaded, so on an
encrypted account nothing you type is sent anywhere.

### Saved views

Press `V` to list the views you have saved in OpenTodo. Each shows how many
open tasks it lists, and `★` marks the ones pinned to your sidebar, which
come first. Type to narrow the list, choose with `↑` `↓`, and press `enter`:
the view opens in place of the list you were in, with its name and count in
the header.

otclip lays a view out as it is set up in OpenTodo:

- **Grouping**: by project (Inbox first, a sub-project as `Work › Client A`),
  by due date (*Earlier*, today, tomorrow, each later day, *No date*), by
  deadline, by priority, by label (a task appears under each of its labels),
  or not at all.
- **Order**: by due date, priority, creation date, deadline, title or the
  order you dragged the tasks into, in the view's direction. Tasks without
  the date sorted by come last. A view ordered by urgency or by a custom
  field is shown by due date.
- **Completed tasks**: a view set to show them lists them in a *Completed*
  group at the end, and `c` on one reopens it.
- **Nest subtasks**: with it on, a subtask is indented under its parent.
  Otherwise the list is flat and a subtask names its parent.

Every task key works in a view. A task that no longer matches after a change
leaves it. A task added with `n` gets no date unless you type one, and is
listed only if it matches the view. `esc` closes the view and puts you back
where you were, `tab` closes it and goes to the next list, and `/` closes it
to search.

A view's query is worked out on your machine, by OpenTodo's own rules: open
tasks only unless the query asks for completed ones, and nothing from
archived projects. Nothing is sent to the server, so this works on an
encrypted account too. When a query names a label, project or section you no
longer have, a note above the tasks says so (`No label named "calls"`).

What otclip doesn't do:

- It only shows views. Create, change and delete them in OpenTodo.
- Dashboards aren't listed, and a view laid out as a board is shown as a
  list. Rows look as they do everywhere in otclip, whatever the view hides.
- It can't work out queries that use tracked time (`tracked > 1h`), custom
  fields, workspaces, desk requests, `billable`, `available`, or another
  member's name (`assigned: sam`; `assigned: me` works). Such a view is
  marked in the list and shows the reason in place of tasks, so you never
  see results that differ from OpenTodo's.
- `this week` in a query starts on Monday, OpenTodo's default. If you chose
  another first day of the week there (Settings → Language and region → Date
  and time), set [`week_start`](#configuration) to match.

### Notes

A task with notes shows `≡` under its name, and `enter` shows the notes in
its details. Press `N` on a task to write or edit them:

- The editor opens with the notes the task has, and the cursor at their end.
  It grows as you type, up to eight lines, then scrolls.
- `enter` saves. For a **new line**, the bar at the bottom names the key to
  press in your terminal:
  - `shift+enter`, in terminals that tell it from `enter`: those with the
    kitty keyboard protocol, such as kitty and Ghostty.
  - `alt+enter` anywhere else, such as VS Code's terminal. In a terminal that
    sees `shift+enter` as `enter`, `shift+enter` saves.
  - `ctrl+j` also works, unless your terminal keeps it for itself: VS Code
    hides its panel, so use `alt+enter` there.
- Pasted text keeps its lines.
- `esc` cancels and leaves the notes as they were.
- Saving the notes **empty** removes them.
- `u` puts the notes back as they were.
- On an **encrypted** account the notes are encrypted on your machine, like
  the title. Notes that otclip couldn't decrypt can't be edited, so they are
  never overwritten.

### Energy

OpenTodo's Energy levels say how much energy a task asks for, so you can pick
the next one by how much you have. Press `Y` on a task to set its level:

- The list shows **Deep**, **Medium**, **Low** and **None**, with a tick on
  the level the task has. Press a level's letter (`d`, `m`, `l` or `n`), or
  choose with `↑` `↓` and `enter`. `esc` leaves the task as it was.
- The task then shows `↯ deep`, `↯ medium` or `↯ low` under its name, and
  `enter` lists the level in its details. **None** takes it off.
- `u` puts the old level back.
- In quick-add, `~deep`, `~medium` or `~low` (or just `~d`, `~m`, `~l`) sets
  it as you type the task.
- A [saved view](#saved-views) can filter by it: `energy: low & today` lists
  today's easy wins.

OpenTodo shows the level on its own rows once **Energy levels** is turned on
there. The level isn't task content, so it is stored unencrypted, like the
priority.

### Estimates

A task with an estimate shows it under its name (`◷ 15m`). Press `e` (for
estimate) on a task to set or change it:

- The prompt opens with the estimate the task has. Type a length in minutes
  or hours and press `enter`:

  | You type                         | Estimate           |
  | -------------------------------- | ------------------ |
  | `45`, `45m`, `45min`             | 45 minutes         |
  | `2h`, `2 hours`                  | 2 hours            |
  | `1h30`, `1h30m`, `1:30`, `1.5h`  | 1 hour 30 minutes  |
  | `none` (or `0`)                  | no estimate        |

- The line under the prompt shows how otclip reads what you typed, or why it
  can't be saved. An estimate is 7 days at most.
- `esc` leaves the estimate as it was, and `u` puts the old one back.
- In quick-add, write the estimate after a `+`: `+30` (minutes), `+30m`,
  `+2h`, `+1h30`. `45min` and `2h` work without the `+`.

OpenTodo's calendar draws a task that has a due time as a block of this
length.

### Deadlines

A task has two days. Its **date** is the day you plan to work on it, set with
`t`, `T` and `m`. Its **deadline** is the day it must be done by: a report
planned for Tuesday that your boss needs on Friday. A task with a deadline
shows it under its name (`⚑ due Dec 11`, red once the day has come). Press
`d` (for deadline) on a task to set or change it:

- Type a day and press `enter`:

  | You type                          | Deadline                                 |
  | --------------------------------- | ---------------------------------------- |
  | `today`, `tomorrow`               | that day                                 |
  | `fri`, `friday`, `next fri`       | the next Friday                          |
  | `+3`, `+3d`, `+2w`                | 3 days or 2 weeks from today             |
  | `12-24`, `12/24`, `2026-12-24`    | that date, the next time it comes round  |
  | `none`                            | no deadline                              |

- The line under the prompt shows how otclip reads what you typed, or why it
  can't be saved. The line at the bottom names the deadline the task has now.
- `esc` leaves the deadline as it was, and `u` puts the old one back.
- The date stays as it is: a deadline never moves the day a task is planned
  for, and `t`, `T` and `m` never move the deadline. (Moving a
  [repeating task](#repeating-tasks) as a whole is the exception: its
  deadline moves by as many days.)
- A task shows up in **Today** once its deadline has come, whatever its date.
  In the **Inbox** a deadline alone doesn't sort a task out, so it stays there
  until you give it a date or a project.
- In quick-add, write `by` or `deadline` before the day, after the date if
  there is one: `Send the report tomorrow by fri`. With a time
  (`Call back by 5pm`, `Pay tax by fri 5pm`) it is the date and time
  instead, because a deadline has no time.

### This Evening

**This Evening** is a group at the end of Today for what you'll do once the
day's work is done, as in OpenTodo. Press `E` on a task to put it there, and
`E` again to take it out:

- The task keeps its date and time. One due today moves to This Evening at
  once; one due another day goes there on that day, and shows `☾ evening`
  under its name until then. `enter` lists it in the details.
- A task with no date waits for one: `T` or `m` gives it a day.
- `u` puts it back as it was.
- In quick-add, `tonight` or `this evening` makes a task due today and puts
  it in This Evening, and a time still sets the due time:
  `Call Ana tonight at 8pm`. With a date as well (`Movie night fri this
  evening`), it is that day's evening. The same words work in the
  [edit line](#editing).

### Settings and themes

Press `,` for the settings. `↑` `↓` choose a setting, `enter` changes it, and
`esc` closes them. A change applies at once and is written to your
[config file](#configuration), which keeps its other lines and comments.

**Theme** is the one setting so far. `enter` lists the themes: move through
them and the whole screen shows each one as you go. Type to narrow the list,
`enter` uses the theme selected, and `esc` goes back with the theme you had.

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

- **Terminal** uses your terminal's own colours, so it follows whatever
  scheme the terminal has, light or dark. Its keycaps use Dracula's colours.
- Every other theme is one of the fourteen editor palettes in OpenTodo's
  theme catalogue. It sets the background and text too, so otclip looks the
  same in any terminal: it paints its screen and sets the terminal's own
  background and text colour while it runs, and gives them back when you
  quit. These themes need a terminal with 24-bit colour, which most have; in
  one with fewer colours they are shown with the nearest it has.
- OpenTodo's own two themes, OpenTodo Light and OpenTodo Dark, aren't
  included.
- The theme is otclip's alone. It doesn't read or change the theme you chose
  in OpenTodo.

The palettes are the work of their authors, each published under the MIT
licence: [Catppuccin](https://github.com/catppuccin/catppuccin),
[Dracula](https://github.com/dracula/dracula-theme),
[Gruvbox](https://github.com/morhetz/gruvbox),
[Nord](https://github.com/nordtheme/nord), Atom's
[One Dark](https://github.com/atom/one-dark-syntax) and
[One Light](https://github.com/atom/one-light-syntax),
[Rosé Pine](https://github.com/rose-pine/rose-pine-theme),
[Solarized](https://github.com/altercation/solarized) and
[Tokyo Night](https://github.com/enkia/tokyo-night-vscode-theme). otclip is
not affiliated with these projects.

### Labels

A task's labels show under its name, in pink (`@errands`). Press `l` on a task
to change them:

- The list shows every label, the task's own first with a `✓`. Type to narrow
  it (a leading `@` is fine), and choose with `↑` `↓`.
- `enter` on a label the task **doesn't have** adds it. `enter` on one it
  **has** (`✓`) takes it off. `esc` cancels.
- To **create** a label, type a name that no label has and press `enter` on
  `+ create @name`: the label is made and added to the task. Names differing
  only in case, or in `-` and `_` for spaces, count as the same label, so
  you don't make a second "errands" by accident.
- `u` puts the task's labels back as they were. A label you created stays, for
  other tasks.
- On an **encrypted** account a new label's name is encrypted on your machine,
  like a task's title.

`l` changes one label at a time; press it again for another. You can also
label a task as you add it (`n`, then `Buy milk @errands`), and list a
label's tasks with [`/` and `@label`](#searching). Renaming, recolouring and
deleting labels is done in OpenTodo's app.

### Moving to a project

Press `p` to pick a project. The list shows the Inbox and your open
projects in OpenTodo's order, with the task's current one marked. Type to
filter (`wo` finds `#Work`), use `↑` `↓` to choose, `enter` to move and
`esc` to cancel. `u` moves it back.

- The task's **subtasks** move with it.
- A **subtask** moved on its own leaves its parent and becomes a task of its
  own in the new project, because OpenTodo keeps subtasks in their parent's
  project.
- The task leaves its **section**, since sections belong to a project.
- A **repeating** task moves as a whole series.
- On an **encrypted** account, moving a task into a project someone else
  shares with you writes its title and notes in plaintext, so the people you
  share with can read them, as OpenTodo does. Moving it back to one of your own
  projects encrypts them again.

### Moving to a date and time

`m` takes a day, a time of day, or both in either order. As you type, the line
below shows how it reads (`→ Tomorrow · Thu Dec 3 at 12:00`).

| You type                                         | The task moves to                              |
| ------------------------------------------------ | ---------------------------------------------- |
| `tomorrow`, `fri`, `+3`, `12-24`                 | that day, at the time of day it already had    |
| `tomorrow 12pm`, `tomorrow noon`, `fri at 9:30`  | that day, at that time                         |
| `3pm`, `16:00`, `noon`                           | that time, on the day it is due                |
| `tomorrow no time`, `all day`                    | that day (or the same one), with no time       |

- A **day** is `today`, `tomorrow`, a weekday name (`fri`, `friday`,
  `next fri`), an offset (`+3`, `3`, `+3d`, `+2w`) or a date (`12-24`, `12/24`,
  `2026-12-24`). Any other day, such as `next week` or `in 10 days`, is read by
  the server's date parser. Only those words are sent, never the task.
- A **time** is `4pm`, `4:30pm`, `4 pm`, `16:00`, `noon`, `midday` or
  `midnight`, optionally after `at`. A number on its own is days, not a time:
  `3` is three days from today.
- A time alone keeps the task's day. For a task that is overdue or has no
  date, it means today.
- `no time`, `all day` and `anytime` remove the time of day.
- `t` and `T` only change the day, and keep the time.
- A [repeating task](#repeating-tasks) takes the new time as a series.

## Commands

| Command                    | What it does                                                            |
| -------------------------- | ----------------------------------------------------------------------- |
| `otclip`                   | open otclip on Today, with the Inbox and Upcoming a `tab` away          |
| `otclip add TASK…`         | add a task from the shell ([more](#adding-a-task-from-the-shell))       |
| `otclip today`             | print today's tasks and end ([more](#printing-a-list))                  |
| `otclip inbox`             | print the Inbox                                                         |
| `otclip upcoming`          | print the days ahead                                                    |
| `otclip init`              | set the server and token, check the connection, unlock encryption       |
| `otclip unlock`            | unlock an encrypted account on this machine (asks for the passphrase)   |
| `otclip unlock --recovery` | unlock with your recovery key instead                                   |
| `otclip lock`              | delete the stored encryption key                                        |
| `otclip status`            | show the config file, server, account, token, encryption and version    |
| `otclip demo`              | [try otclip](#try-it-first-otclip-demo) on a made-up account            |
| `otclip version`           | print the version                                                       |

Every command accepts `--config FILE` to use another config file, before the
command: `otclip --config FILE status`.

### Adding a task from the shell

`otclip add` adds a task and ends, for when a thought shouldn't cost you your
place: from a shell, a script, or a launcher's keyboard shortcut.

```sh
otclip add "Call mom tomorrow 4pm p1 #Family"
# Added “Call mom” · Tomorrow · Thu Dec 3 at 16:00 · #Family
otclip add Buy stamps
# Added “Buy stamps” · the Inbox
```

- The words are read as in [quick-add](#quick-add): a date and time, a
  deadline (`by fri`), `p1`…`p4`, `#project`, `@label`, `~deep`, `+30m` and
  `every …`. With no date and no project the task goes to the
  [Inbox](#the-views).
- **Put the task in quotes** when it has a `#` or an `@`: bash, zsh and
  PowerShell read those themselves, so `otclip add Call mom #Family` would
  lose the project.
- With nothing after `add`, otclip reads the tasks from its input, one for
  each line: `pbpaste | otclip add`, or `otclip add < tasks.txt`.
- On an [encrypted account](#end-to-end-encryption) the title is encrypted
  on your machine, as in otclip itself, so the account has to be unlocked
  here first (`otclip unlock`). OpenTodo's own `ot add` can't do this: the
  server refuses a plaintext title for an encrypted account.
- It prints where each task went, and exits with an error if one couldn't be
  added.

### Printing a list

`otclip today`, `otclip inbox` and `otclip upcoming` print what the list of
that name shows in otclip, and end: for a look without opening it, a
terminal's greeting, a status bar or a script.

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

- Each group has its title and count, then a task on each line: its title,
  its day when the group doesn't say it, its time, `↻` for a repeat, the
  project, labels, priority (`p1` to `p3`), deadline, estimate and energy.
  Subtasks are indented under their parent.
- `otclip today` starts with [today's focus](#todays-focus), as the screen
  does. `otclip upcoming` prints its own days only.
- An empty list says so (`Nothing due today.`).
- `--json` prints the same tasks as a JSON array, for scripts: `group`, `id`,
  `title`, `due`, `time`, `deadline`, `project` and `labels` (by name),
  `priority`, `estimate_minutes`, `energy`, `recurrence`, `parent_id` and
  `evening`. `otclip today --json | jq length` counts today's tasks.
- On an [encrypted account](#end-to-end-encryption) the titles are decrypted
  on your machine, so the account has to be unlocked here first
  (`otclip unlock`). OpenTodo's own `ot today` shows such titles as
  ciphertext.

## Configuration

`otclip init` writes the config file for you, in your user config directory:

| System  | Path                                               |
| ------- | -------------------------------------------------- |
| Linux   | `~/.config/otclip/config.toml`                     |
| macOS   | `~/Library/Application Support/otclip/config.toml` |
| Windows | `%AppData%\otclip\config.toml`                     |

See [config.example.toml](config.example.toml) for a commented example. All
options:

| Option             | Default  | Meaning                                                         |
| ------------------ | -------- | --------------------------------------------------------------- |
| `server`           | none     | your OpenTodo server, e.g. `"https://todo.example.com"`         |
| `token_command`    | none     | a command that prints the API token                             |
| `token`            | none     | the API token itself (keep the file `chmod 600`)                |
| `upcoming_days`    | `14`     | how many days ahead Upcoming looks                              |
| `refresh_interval` | `"2m"`   | background refresh, e.g. `"30s"` or `"5m"`; `"0"` turns it off  |
| `quick_add`        | `"auto"` | `"auto"`, `"server"` or `"local"` (see [Quick-add](#quick-add)) |
| `week_start`       | `"mon"`  | first day of the week in saved views: `"mon"`, `"sun"`, `"sat"` |
| `update_check`     | `true`   | look for a newer otclip at startup; `false` turns it off        |
| `theme`            | none     | a [theme](#settings-and-themes), such as `"tokyo-night"`        |

Environment variables override the file:

| Variable          | Meaning                                               |
| ----------------- | ----------------------------------------------------- |
| `OPENTODO_SERVER` | the server address                                    |
| `OPENTODO_TOKEN`  | the API token (wins over `token` and `token_command`) |
| `OTCLIP_CONFIG`   | the config file to use                                |

Next to the config file, otclip keeps two folders, each with one file per
server, readable only by you:

- `keys/`: your account key, on an encrypted account (see
  [End-to-end encryption](#end-to-end-encryption)).
- `devices/`: this computer's device id and clock for writes that go through
  OpenTodo's sync protocol ([today's focus](#todays-focus)). They are not
  secrets. Deleting the file only makes otclip count as a new device.

### Token sources

otclip looks for the API token in this order and uses the first it finds:

1. **`OPENTODO_TOKEN`** in the environment. otclip stores nothing. This is
   handy for a one-off run: `OPENTODO_TOKEN=ot_… otclip`.
2. **`token_command`**: a command, run with `sh -c` (`cmd /C` on Windows).
   The first line it prints is the token. Some examples:

   ```sh
   pass show opentodo/token                         # pass
   op read "op://Personal/OpenTodo/token"           # 1Password CLI
   security find-generic-password -s opentodo -w    # macOS Keychain
   secret-tool lookup service opentodo              # GNOME Keyring
   ```

3. **`token`** in the config file. otclip writes the file readable only by
   you, and warns if that ever changes.

`token_command` runs as you, so otclip won't run it from a config file that
anyone else can change, and warns when your group can.

This repository never contains a server address or token, and its
`.gitignore` excludes config and key files.

## End-to-end encryption

OpenTodo can encrypt your task content so that the server only stores
ciphertext. otclip fully supports this.

**Unlocking.** The first time you run otclip (or `otclip init`, or
`otclip unlock`), it asks for your **encryption passphrase**. This is the one
you set in OpenTodo, not your login password. otclip then:

1. fetches your wrapped key record from the server,
2. derives a key from the passphrase on your machine (PBKDF2-SHA-256, at
   least 600,000 iterations) and unwraps your account key with it (AES-KW),
3. stores the account key in an owner-only file in a `keys` folder next to
   the config file, the same approach as OpenTodo's official `ot` CLI.

The passphrase is never stored or sent anywhere. If you've lost it, use
`otclip unlock --recovery` with your recovery key.

**Reading and writing.**

- Task titles and notes, the names of projects, labels and sections, and the
  names and queries of saved views are decrypted locally (AES-256-GCM; both
  `enc:v1` and `enc:v2` values).
- Titles and new label names are encrypted before they're sent. A new task is
  created first and its title is then written encrypted for its id, so the
  server never sees it in plaintext.
- Quick-add lines are parsed on your machine (see [Quick-add](#quick-add)).
- Tasks in projects that someone else shares with you stay in plaintext, as
  in OpenTodo.

**Locking.** `otclip lock` deletes the stored key. If you change your
passphrase in OpenTodo, the stored key keeps working, but `otclip status`
reports it as stale; run `otclip unlock` to refresh it. If encryption is
turned off and on again, you'll need to run `otclip unlock` again.

**Safety checks.** otclip refuses a key record with fewer than 600,000 or
more than 10,000,000 iterations, or one older than the record it was unlocked
from. A value it can't decrypt shows as `[Cannot decrypt]`.

**Text from the server.** Titles, notes and names come from the server, and
in a shared project from other people. Before showing or printing them,
otclip removes the control characters a terminal would obey (escape
sequences that could rewrite the screen, change the window title or write
to your clipboard) and the invisible characters that can reverse how text
reads. Titles and names are kept to one line.

**Plain http.** otclip warns when the server's address is `http://` to
another computer, since the API token would cross the network unencrypted,
and it never follows a redirect from `https://` to `http://`.

## Troubleshooting

| Problem                                           | What to do                                                                     |
| ------------------------------------------------- | ------------------------------------------------------------------------------ |
| `no server configured`                            | run `otclip init`, or set `OPENTODO_SERVER`                                    |
| `no API token`                                    | run `otclip init`, set `OPENTODO_TOKEN`, or set `token_command`                |
| `… rejected the API token`                        | the token was revoked or mistyped: create a new one and run `otclip init`      |
| `token_command failed`                            | run the command yourself to see its error (is your password manager unlocked?) |
| changes fail with `insufficient_scope`            | the token is read-only: create a **Full** token                                |
| `changing today's focus needs … Full access`      | the token is read-only or limited: create a **Full** token for the account     |
| `today's focus was changed on another device …`   | another device changed it at the same moment and won: press `r` and try again  |
| `this account uses end-to-end encryption`         | run `otclip unlock` in a terminal                                              |
| `… could not be decrypted`, or `[Cannot decrypt]` | encryption was reset elsewhere: run `otclip lock`, then `otclip unlock`        |
| `Couldn't load your saved views`                  | your server may be older than saved views; the tasks still load without them   |
| `… is readable by others; run: chmod 600 …`       | run the `chmod` shown; the file holds your token or key                        |
| `… is plain http: your API token is sent unencrypted` | use an `https://` address; plain http is only safe to a server on this computer |
| `the server redirected to …, which isn't https`   | the server sent otclip to plain http; fix the server, or use the address it should be |
| `not running token_command: anyone can change …`  | run the `chmod` shown, so only you can change the config file and its folder   |
| boxes or `?` instead of `○ ◔ ◑ ● ↻ ⚑ ◷ ↳ ≡`       | use a terminal font with Unicode symbols                                       |

`otclip status` shows the config file in use, the server, your account, the
token's scope, whether encryption is off, locked, unlocked or stale, and
otclip's version with whether a newer one is out.

## Development

```sh
go test ./...                                     # all tests
go run ./internal/fakeserver/cmd -passphrase pw   # an in-memory OpenTodo
# paste the export line it prints into another terminal, then:
go run ./cmd/otclip
```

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
| `internal/config`     | the config file, environment variables and token sources        |
| `internal/pushsync`   | writes through OpenTodo's sync protocol (today's focus)         |
| `internal/update`     | asks GitHub whether a newer release is out                      |
| `internal/fakeserver` | an in-memory OpenTodo for tests, the demo and the picture       |

The picture at the top of this file is `docs/today.svg`. To redraw it after
the interface changes, run `scripts/screenshot.sh`. It drives otclip against
the fake server with a few key presses and renders the screen with
[freeze](https://github.com/charmbracelet/freeze)
(`go install github.com/charmbracelet/freeze@latest`), using the DejaVu Sans
Mono font (`fonts-dejavu-core` on Debian and Ubuntu).

For a picture of otclip in a real terminal, run
[`otclip demo`](#try-it-first-otclip-demo) (or `go run ./cmd/otclip demo`
from a clone) and use your system's screenshot tool. Its account is
`seedDemo` in `internal/fakeserver/demo.go`: add to it when a new feature has
nothing to show. The tests use the smaller account in `fakeserver.go`, whose
counts they rely on.

The interface tests drive the real Bubble Tea model with key presses against
the fake server, encrypted and not, and check that no plaintext reaches it.
The encryption code is checked against the RFC 3394 key-wrap vector and
OpenTodo's published interoperability vectors.

When you change behaviour, keys, commands or options, update this README in
the same change.

### Releases

To release, bump `version` in
[cmd/otclip/version.go](cmd/otclip/version.go) in its own pull request.
When it merges, the release workflow
([.github/workflows/release.yml](.github/workflows/release.yml)) runs the
tests, builds the programs for Linux, macOS and Windows, tags `vX.Y.Z`, and
publishes a GitHub release. The release carries the programs, `checksums.txt`,
and notes written by `scripts/release-notes.sh`: the release pull request's
description (a summary of what's new, written for users), a download table,
and the pull requests merged since the last release. A merge that doesn't
change the version releases nothing.

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss).

otclip is an independent project and is not affiliated with OpenTodo.

## License

[MIT](LICENSE)
