# Underswell on a Mac with an Apple chip

[Español](../es/mac.md)

The Mac is new: it has been tried on one machine only. Underswell runs on it inside a Linux of its own. You do
not need to know Linux: one line installs it, and you use it from Terminal and from your browser.

## What you need

- A Mac with an Apple chip (M1 or newer) and macOS 13 or newer.
- 8 GB of memory (16 GB is better) and 20 GB of free disk space.
- An account at Claude or ChatGPT, or an OpenCode key.

## 1. Install

1. Open **Terminal** (press Command and Space, write Terminal, press Enter).
2. Paste this line and press Enter. Do not write `sudo`:

       curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

3. Wait for `underswell: installed`. The first time takes a while, most of it downloads.

If something stops, read the last lines, and paste the same line again.

## 2. Your password and your provider

Open a new window of Terminal:

    underswell up

Open in your browser the address that it shows last and choose your password. The user name is `underswell`. That
address works once, for one hour: `underswell up` gives a new one. The page then shows the steps that are left and
their commands. If you prefer the terminal, `underswell enroll` makes the account.

Connect your provider:

    underswell login claude

`login` shows an address: open it in your browser and follow the steps. For ChatGPT write `underswell login codex`;
for OpenCode, `underswell login opencode`.

## 3. Your project

Its folder must be inside your home folder:

    underswell project add --open shop "$HOME/projects/shop"

If macOS asks whether a program may read your files, allow it. For a folder outside your home folder, such as
one on another disk, share it first (the machine restarts):

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --folder /Volumes/work

## 4. The console

Open the address that the installer printed last, usually http://127.0.0.1:7421/app/ (it ends in
`/console/sign-in` when the release brought no console). The user name is `underswell`, with the password of step 2.

## Good to know

- To upgrade, run the line of step 1 again. It places the newer release beside yours and, at the end, says what
  to type: `underswell upgrade VERSION`.
- After a restart, sign in and wait about two minutes: Underswell comes back by itself.
- On the Mac's usual disk `Case.txt` and `case.txt` are one file: a project that has both shows only one.

## Remove it

This removes Underswell **with the projects, tasks and sessions that are kept in it**. Your folders stay.

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --remove
