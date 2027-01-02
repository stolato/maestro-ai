<div align="center">

<img src="docs/icone.png" width="112" alt="">

# Maestro AI

**English** · [Português](README.pt-BR.md)

**Talk to a PM and follow the [Claude Code](https://code.claude.com) agents at work on your project.**

App for macOS and Linux · Go + [Wails](https://wails.io) · [MIT license](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/conversa-dark.png">
  <img src="docs/conversa-light.png" width="860" alt="The Maestro window: in the sidebar, the inbox, the PM, two agents running, the changes and the documents; in the center, the conversation with the PM, with links to the files it mentions and a message in the queue">
</picture>

</div>

You talk only to the PM. It splits the work among the agents of the project (backend, mobile, web, UX…), and Maestro shows who is running, who has finished and who needs you.

The app uses the Claude Code installed on your computer, with your login and the agents you already have in `.claude/agents`. It is an independent project, not affiliated with Anthropic.

The app speaks English and Portuguese. It follows the language of the system, and you can change it in **Settings → Appearance**. The screenshots here are in Portuguese.

## What you can do

The shortcuts below are the macOS ones. On Linux, use `Ctrl` instead of `⌘`.

### Follow the agents

- Open the thread of an agent, see what it is doing and go back to the PM with `Esc`.
- Stop one agent without interrupting the others.
- Close the window without stopping anyone at work: the app stays in the Dock, like Mail. When you come back, a summary shows what finished and what was committed.
- Get a notification when the PM answers or needs you.
- Queue messages with `⌘Enter`: each one goes when the current work ends. The queue pauses on an error, an interruption or a question.
- Know if the PM has read what you sent in the middle of the work: the message is marked as waiting until it gets it.
- Copy a whole answer or just one block of code.
- See in the Dock icon how many are working, or a **!** when someone is waiting for you.

### Work on several projects

Switch projects in the menu under the project name, and the agents of the previous one go on. The menu shows where someone is working, has finished or needs you, and the notification takes you straight to the conversation.

- **Inbox** (`⌘I`) gathers the decisions and answers waiting for you in all projects, so you can reply in one place.
- **Switch conversations** by clicking the name of the current one, in the sidebar: the list has a search, dates and what is working or waiting for you.
- **Go to** (`⌘K`) opens a project, conversation, agent, document or file.
- **Open file by name** (`⌘P`) searches only the name of the file. With a `/`, the folder too.
- **Search** (`⇧⌘F`) looks for what was said in the conversations of all projects and opens at the message.

<img src="docs/pendencias.png" width="760" alt="The inbox with two projects: a multiple choice decision in one and an answer from the PM in the other, with a field to reply">

### Work in parallel on the same project

Next to the new conversation button, **New parallel task** asks only for what should be done. The app names it, creates a folder and a branch just for it (a git *worktree*) and the PM starts, in a conversation of its own. Nobody touches the files of the other.

<img src="docs/tarefas.png" width="760" alt="A project with three parallel tasks in the sidebar: one has finished, one is working and one waits for a decision. Above the message box, a bar says the work is only in the task, with the Finish button">

- Tasks show in the sidebar, with what each one is doing. One click switches between them.
- A task starts from the last commit of the current branch. The `.env` is copied only if you tick the box.
- A command of yours, such as `npm install`, can prepare each new task. You choose it in **Settings → Automation**.
- A bar in the conversation says where the work is: only in the task, or already in the project. **Finish…** commits, with a suggested message, and merges into the branch of the project, only on your computer. If there is a conflict, nothing changes in the project, and a button asks the PM to solve it inside the task. If you prefer, push the branch and open a pull request.
- Closing a task deletes its folder, but only if there is nothing left to commit, save, answer or send from the queue. The branch stays if it has commits the project does not have yet.

<img src="docs/concluir.png" width="460" alt="The window to finish a task: the files that changed, the commit message already suggested and the button to commit and merge into main">

### Decide step by step

The questions of the PM become multiple choice, with a review before sending. Permission requests show up in the same place.

<img src="docs/decisoes.png" width="760" alt="The PM asking for two decisions, with multiple choice options and a recommended one">

### Git: review, commit and see the history

See the uncommitted changes by folder, with the code colored as in an editor. The commit is always at hand, below the files.

- Comment on the lines of the diff by clicking the number, and send all comments to the PM at once.
- Run a command of yours, such as the tests, when an answer ends and something changed. The result shows in the changes and in the notification, and a button sends the error to the PM.
- Commit only the files you select, with a message of yours or one suggested by Haiku.
- See the branch at the top of any screen and, right there, switch to another, local or remote, or create one, without losing what is not committed.
- Pull the new commits from the remote, only when it can move forward without a merge and nobody is working on the project. If both sides changed, a button asks the PM to join them.
- Push the commits to GitHub or another remote (never forced) and open the pull request page in the browser.
- See the **history** as a tree of commits, of all branches or only the current one, with what was not pushed yet marked. Click a commit to see its message, its files and the diff of each, or to ask the PM about it.
- From a commit, create a branch, copy the hash, open it on the site or undo it with a new commit (revert). If there is a conflict, everything goes back to how it was. The app does no reset, rebase or forced push.
- Search commits by message, author or hash, and see only those of one file, in the **⋯** at the top of it.
- Files that usually hold passwords and keys (`.env`, `.pem`, `id_rsa`…) show in the list, but without their content, which is also left out of the message suggestion.
- Discard the changes of a file. A copy stays in the `discarded` folder, next to the settings of the app.

<img src="docs/mudancas.png" width="760" alt="The Git page: the check that passed, the commits to push, the diff of a file with a comment on a line and, below, the commit message">

<img src="docs/historico.png" width="760" alt="The history of the project: the tree of commits with the branches, a tag, the authors, the dates and the commits not pushed yet">

### Read and edit the files of the project

Read any file and make quick changes without opening an IDE. What git ignores and files with passwords and keys do not show, except `.env` files, whose content stays hidden until you ask for it.

- Click a path an agent mentioned: `run.go:42` opens at the line.
- Edit as soon as it opens, with colors, automatic indentation, find and replace (⌘F) and several cursors. ⌘S saves. The words of the file itself are suggested, and **Tab** accepts.
- Open several files, each in its tab. The tabs come back when you open the app again. Right-click a tab to close it, the others or all.
- Never lose what was not saved, even if the app closes. The text is kept next to the settings of the app, except that of an `.env`, which is never copied: before quitting with one of them unsaved, the app asks.
- Compare the two versions side by side when an agent changes the file you are editing, and choose what stays.
- See, next to the line number, what changed since the last commit.
- Search for a text in all files (`⌥⌘F`). From `.env` files, only the name of the variable shows.
- Format on save, with the Prettier of the project or `gofmt`. You turn it on in each project, in **Settings → Editor**, because Prettier may run code of the project.
- Open the file in your IDE, at the same line, in the **⋯** at the top.
- Create, rename, move and delete files and folders, with the **⋯** or a right-click. What is deleted goes to the `discarded` folder.
- Open the **Files** tree, with an icon for each type and a mark on the changed ones.
- Read `.md` documents already formatted. Each open item of `BACKLOG.md` has a button to ask the PM for it.
- See who changed each line, in which commit and when: at the end of the line of the cursor or, in the **⋯**, in a column for the whole file. Rest the mouse on it, or use `⌥⌘B`, to see the full message and ask the PM why it changed. One click opens the commit.
- Ask the PM about the open file, or only about the selected lines.
- Enlarge images with a click, the mouse wheel or the trackpad.
- Keep the lists of documents and files on the left or on the right.

<img src="docs/arquivos.png" width="760" alt="Two files open in tabs: next to the code, who changed each line and when, and the lines not committed yet; on the right, the documents and the file tree">

### Control model and cost

<img src="docs/ajustes.png" width="460" align="right" alt="Settings divided into sections, with the model and the share of the cost of each agent of the project">

- Choose the model of the PM and of each agent, in **Settings**, which separate what applies to all projects from what applies only to the open one.
- See how much each one weighs in the cost of the conversation. It is an estimate at list prices.
- Follow the limit of the session and of the week, with the time they reset.
- Go on by itself when the limit resets, if you turn the option on.
- Keep the computer awake, and on the Mac the screen on too, only while there is work.
- Choose the language (English or Portuguese), the theme (light, dark or same as the system) and the text size of the conversation.

<br clear="both">

### Build a team

In a project without agents, Maestro is a regular chat with Claude. It can analyze the project, say if agents are worth it and propose a team for you to choose.

You can also start from a goal. In **Build a team** (⌘K or Settings), type for example "launch this project": Claude looks for skills in the catalog and proposes the agents. Only what you choose is created and installed, and only in this project.

### Install skills

In **Skills**, on the sidebar, search the catalog of Claude Code, filter by store and install, update or remove. What you install works in all projects. In **Stores** you can add a GitHub repository with other skills.

Skills come inside plugins, which may also bring agents, MCP servers and commands that run on your computer. Maestro shows where the code comes from and asks before installing.

### Reuse prompts and commands

Save what you often ask in **Prompts**, for all projects or just one. Then type `/` and the name in the message: the text goes into the box and you can change it before sending.

The `/` also lists the commands and skills of Claude Code, such as `/compact`, `/context` and `/code-review`, and their answer shows in the conversation. `/skills` shows the whole list and `/clear` opens a new conversation.

<img src="docs/comandos.png" width="760" alt="The list opened by typing a slash in the message: the saved prompts and, below, the commands of Claude Code">

### Send screenshots and files

Paste a screenshot with `⌘V`, or paste, drag or choose files of up to 20 MB. Files copied in Finder can be pasted too. The PM passes the path on to the agent that needs to see it.

## Install

You need a Claude account (Pro, Max or Console).

### macOS

Needs macOS 12 or newer.

1. Download the DMG of the [latest version](https://github.com/stolato/maestro-ai/releases/latest). It works on Intel and Apple Silicon Macs.
2. Drag Maestro to the Applications folder and open it from there.
3. macOS will block it the first time, because the app has no paid signature from Apple. Go to **System Settings → Privacy & Security** and click **Open Anyway**.
4. The welcome screen installs [Claude Code](https://code.claude.com) with the official installer, if you do not have it yet, opens the login and asks for the folder of the project.

<img src="docs/boas-vindas.png" width="560" alt="The welcome screen in three steps: Claude Code installed, sign in to the account and choose the project">

**Updates:** the installed version shows in **Maestro → About Maestro** and in Settings. The app asks GitHub when it opens and every 6 hours. When there is a new version, the **Update** button appears. It replaces the app and opens it again, without interrupting anyone at work.

**Notifications:** macOS only allows them for apps signed with a certificate. The version in the DMG has none, so to get them you need to build the app on a Mac with an "Apple Development" certificate.

### Linux

Needs WebKitGTK 4.1: `webkit2gtk-4.1` on Arch, `libwebkit2gtk-4.1-0` on Debian and on Ubuntu 22.04 or newer.

1. Download the `Maestro-…-linux-amd64.tar.gz` of the [latest version](https://github.com/stolato/maestro-ai/releases/latest).
2. Extract it and run `maestro/install.sh`. It installs only for your user, without root: the program in `~/.local/bin` and the entry in the application menu.
3. The welcome screen goes on as on macOS. The login opens in your terminal.

Differences from macOS:

- **Closing the window closes the app.** The PMs and agents go on working and show up again when you open Maestro. Opening the app again while it is open only brings the window to the front.
- **Who is working shows in the window title**, for example `Maestro (2)` or `Maestro (!)`, instead of the Dock icon.
- **Pasting screenshots and copied files** uses `wl-paste` (package `wl-clipboard`) on Wayland or `xclip` on X11.
- **Staying awake** uses `systemd-inhibit`: the computer does not suspend by itself while there is work, but closing the lid still suspends it.
- **Update** downloads the new version, installs it in place and opens the app again, as on macOS. If the program is in a system folder, it opens the page of the version.
- Shortcuts use `Ctrl` instead of `⌘`.

### Build

With Go 1.26 or newer. On macOS:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
git clone https://github.com/stolato/maestro-ai.git
cd maestro-ai
./build.sh
open build/bin/Maestro.app
```

`build.sh` signs with your certificate, if there is one. Updates made by the app keep that signature.

Linux does not need the Wails CLI, only GTK 3 and WebKitGTK 4.1 with their headers (`gtk3 webkit2gtk-4.1` on Arch, `libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian and Ubuntu):

```sh
./build.sh
./build/bin/maestro
```

## Shortcuts

On Linux, use `Ctrl` instead of `⌘`.

| Key | Action |
|---|---|
| `⌘1` | Go to the PM |
| `⌘2` to `⌘9` | Go to an agent |
| `⌘N` | New conversation |
| `⌥⌘F` | Search the files of the project |
| `⌃Tab` | Go to the next tab |
| `⌘P` | Open a file by name |
| `⌥⌘B` | See who changed the line of the cursor |
| `⌘K` | Go to a project, conversation, agent, document or file |
| `⌘I` | Inbox of all projects |
| `⌘F` | Search in the conversation |
| `⇧⌘F` | Search the conversations of all projects |
| `⌘,` | Settings |
| `⌘W` | Close the tab of the file on screen. With no file on screen, hide the window: the agents go on, and the Dock icon brings it back (macOS only) |
| `⌘Q` | Quit the app |
| `Esc` | Back to the PM |
| `⌘Enter` | Add the message to the queue, while there is work |
| `Shift+Enter` | Break the line in the message |

## Before you use it

- **The PM acts without asking in many cases.** It runs in the `auto` permission mode of Claude Code. To make it ask more, change it in **Settings → General**.
- **An update of Claude Code may break something.** The app reads the conversations in `~/.claude/projects`, which is an internal format.
- **The app itself only changes the project when you ask:** the `model:` line of the agents, when you choose a model, and what you commit or discard in the changes. Everything else is changed by the PM and the agents.
- **A conversation open in the terminal or in the IDE is read-only** in Maestro until you close it there.

## Develop

```sh
go test ./...                    # on Linux: go test -tags webkit2_41 ./...
node frontend/test/ui.mjs        # the interface, with made-up data; needs Chrome or Chromium
CLAUDE_AGENTS_DIR=/tmp/maestro-dev wails dev
```

A pentest can run by itself before each push. Turn it on once in your clone:

```sh
git config core.hooksPath .githooks
```

First come the attacks already known, which are tests. Then, if something other than texts, images, style and tests changed, the agent in `.claude/agents/pentest.md` reads what is about to be sent. A serious flaw stops the push. Without internet or out of the usage limit, the push goes on with a warning. The report is in `.git/pentest.txt`, and `git push --no-verify` skips it all once.

npm is needed only to change the editor. The result goes to git, and the CI checks that it is up to date:

```sh
cd frontend && npm ci --ignore-scripts && npm run check && npm run build
```

`CLAUDE_AGENTS_DIR` keeps the test data apart from that of the real app. `wails dev` writes over `build/bin/Maestro.app`, so run `./build.sh` when you are done.

| Folder | What is in it |
|---|---|
| `main.go` | Entry point of the app |
| `internal/app` | The window, the PM processes, permissions, attachments, changes and settings |
| `internal/claude` | Reading the conversations of Claude Code and working out the cost |
| `internal/lang` | What the Go side says, in English |
| `frontend/dist` | Interface in plain HTML, CSS and JavaScript. `editor.js` is generated |
| `frontend/src` | The file editor, in TypeScript, with CodeMirror |
| `frontend/test` | Tests of the interface: layout in several sizes and the main actions |
| `build` | Icon; macOS package and DMG in `darwin`; Linux entry, installer and tar.gz in `linux` |
| `docs` | Images of the README |

The version is in `info.productVersion`, in `wails.json`.

### Translate

The texts are in Portuguese in the code, and are the key of their translation: `` tr`…` `` in the interface, `lang.T` and `lang.Error` in Go. English is in `frontend/dist/en.js` and `internal/lang/en.go`, and the tests fail if a text is missing. For a new language, create the two files and add it to `LANGUAGES` (`main.js`), to `languages` (`lang.go`), to the list of languages in `index.html` and to `CFBundleLocalizations`, in both `Info*.plist`. The editor has its few texts in `frontend/src/editor.ts`.

### Publish a version

Change `info.productVersion` in `wails.json`, commit and push the tag with the same number:

```sh
git tag v0.3.0
git push origin main v0.3.0
```

GitHub Actions runs the tests, builds the DMG and publishes it in Releases.

## License

[MIT](LICENSE). The screenshots use a made-up project.
