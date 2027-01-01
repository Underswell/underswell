# Underswell on a Mac with an Apple chip

[Español](../es/mac.md)

You'll install Underswell with one command in Terminal and work in your browser. The installer sets up
a separate Linux environment on your Mac. You don't need Linux experience.

> **Mac support is new.** We've tested the installer on one Mac so far.

## What you need

- A Mac with an Apple chip (M1 or newer) and macOS 13 or newer.
- 8 GB of memory (16 GB is better) and 20 GB of free disk space.
- An account at Claude or ChatGPT, an OpenCode key or a GitHub Copilot account.

## 1. Install

1. Open **Terminal** (press Command and Space, write Terminal, press Enter).
2. Paste this line and press Enter. Do not write `sudo`:

       curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

3. Wait for `underswell: installed`. The first time takes a while, most of it downloads.

If something stops, read the last lines, and paste the same line again.

## 2. Your password and your provider

Open a new window of Terminal:

    underswell up

Open the address on the last line in your browser and choose a password for the `underswell` account.
The link works once and expires after an hour. If you need another one, run `underswell up` again.
The page shows the remaining steps and the commands to run. You can also create the account from the
terminal with `underswell enroll`.

Choose the login command for your provider. For Claude, run the following command.

    underswell login claude

For ChatGPT, run `underswell login codex`. For OpenCode, run `underswell login opencode`.
For GitHub Copilot, run `underswell login copilot`: it asks you to paste a token. See
[GitHub Copilot](install.md#github-copilot).
Open the address shown by `login` in your browser and follow the instructions.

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
- Once you have 0.60, `underswell upgrade` alone upgrades to the newest version.
- After a restart, sign in and wait about two minutes: Underswell comes back by itself.
- On the Mac's usual disk `Case.txt` and `case.txt` are one file: a project that has both shows only one.

## Remove it

This removes Underswell **with the projects, tasks and sessions that are kept in it**. Your folders stay.

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --remove
