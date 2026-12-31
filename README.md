# Underswell

**Work performed by agents. Results backed by evidence.**

[Español](README.es.md) · [www.underswell.ai](https://www.underswell.ai)

Starting something new, or working on a project you already have? Say what you want in your own words.
Underswell puts AI agents to work on it, on your own computer. It runs the tests itself and shows you
what changed and what proves it. You have the last word.

**Underswell builds Underswell.** Its own changes go through the same tasks, tests and review that yours will.

## One task, from words to commit

1. You add your project's folder. An agent works out how to run it, and Underswell repeats those steps in a new
   container to check them.
2. You write what you want, in plain words, and you name the test that must show it works.
3. One step writes that test. It must fail on your project as it is.
4. The next steps make it pass and tidy the code. Underswell runs the tests itself, each time twice.
   Tests that worked before and now fail stop the change.
5. You read the whole change in your browser. You approve it or reject it.
6. You press **Land**. The approved commit goes into your project.

A passed check means that those checks passed. It does not mean that the change has no defects. Read it.

## Meet Bosun

**You sleep. Bosun keeps the work moving.**

Tell Bosun what you want, in your own words. It turns that into small tasks, starts one after the other, lands what
is proved and can be undone, and asks you only about what is yours to decide. You change how it works by talking
with it, not by filling in forms.

[Meet Bosun](docs/en/bosun.md) · [First steps with Bosun](docs/en/first-steps-bosun.md)

Bosun is free and comes in the official images. Its code is not in this repository; what you build from here runs
without it.

## What you need

- A computer with Linux on x86_64, or Windows 10 (22H2) or Windows 11 with WSL2, or a Mac with an Apple chip
  (macOS 13 or newer).
- Docker. On Linux, Docker in rootless mode (the Windows and Mac installers set it up).
- Git.
- 10 GiB of free disk space, or more for large projects.
- Your own account at Claude or ChatGPT, or an OpenCode key. You pay your provider for what the agents use.

## Install

On Linux:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

On Windows, in a normal PowerShell window:

    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

On a Mac, in Terminal:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

**First time?** Follow [these six steps](docs/en/first-steps-python.md#start-here-six-steps), from nothing to your first task
with an example project.

If you have a project (on a Mac, in a new window of Terminal, with the project inside your home folder):

    underswell up
    underswell login claude
    underswell project add --open my-project /path/to/my-project

`underswell up` prints an address: open it and choose your password (in the terminal: `underswell enroll`).
`login codex` connects ChatGPT instead, and `login opencode` connects OpenCode with your key. The web console comes
with the installation, at `http://127.0.0.1:7421/app/`.

## Open mode

`project add --open` takes your folder as it is. You do not choose a language or write configuration.
Know this before you use it:

- Your code is sent to the provider you connected.
- The keys and passwords that are in your project's files are used.
- The outside servers that your project's settings name are cut off from its containers. With
  `--real-services` they are reached, and what an agent does there is real.
- If the folder has no Git repository, Underswell makes one with a first commit.
- When an agent's work passes, Underswell can commit it in your repository, on the branch you added.
- The agent may not manage to run every project. It tells you what did not work, or asks you.

## What it does not do yet

- It does not run natively on Windows or macOS. Windows works through WSL2, and on a Mac it runs in a Linux of
  its own. The Mac is new and has been tried on one machine only. Macs with an Intel chip and other ARM computers
  are not supported.
- Only one project is active at a time.
- Releases are not signed. Downloads are checked by SHA-256 and images by digest.
- Backups stay on the same machine.
- After an upgrade you can go back one release only.

## Licence

Underswell is **source available** under the Elastic License 2.0. You can use it and adapt it for your own
work. Offering it to others as a hosted or managed service needs separate permission. The exact terms are in
[LICENSE](LICENSE).

The web console and Bosun are free and closed; each has its own short licence
([BOSUN-LICENSE.txt](BOSUN-LICENSE.txt); the console's is with each release).

## Guides

- [Install, upgrade and remove](docs/en/install.md)
- [Windows (WSL2)](docs/en/windows.md)
- [Mac with an Apple chip](docs/en/mac.md)
- [Meet Bosun](docs/en/bosun.md)
- [First steps with Bosun](docs/en/first-steps-bosun.md)
- [First steps with the console: two examples in Python](docs/en/first-steps-python.md)
- [Write a task](docs/en/writing-a-task.md)
- [More people: users, mail and who did what](docs/en/people.md)
- [Run the project on another machine](docs/en/prepare-a-machine.md)
- [Report a problem](CONTRIBUTING.md)

Contact: hi@underswell.ai
