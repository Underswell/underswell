# Underswell

**Work performed by agents. Results backed by evidence.**

[Español](README.es.md) · [www.underswell.ai](https://www.underswell.ai)

Underswell is a self-hosted tool for building software with AI agents. Start with an empty folder or a project
you already have. Describe a change in your own words, then open your browser to see the code, the tests
and the results. You decide what goes into your project.

[Try the Python example](docs/en/first-steps-python.md#start-here-six-steps) · [Install Underswell](#install) · [Invite a teammate](docs/en/people.md)

## Why the test comes first

Say you ask an agent to add a discount to your shop. Two items cost 60 and 40. With 10% off, you expect
to pay 90. The agent says the tests pass. **Would those tests have caught the missing discount?**

That's the question behind test-driven development (TDD) in Underswell. You can see the test fail on the
original code and pass after the change. Underswell runs the tests itself, so you can check the evidence
alongside the code.

**Underswell builds Underswell.** We put our own changes through the same tasks, tests and review.

[The Missing Test](docs/en/Underswell-The-Missing-Test.pdf) · A letter from Danilo, founder of Audeliz (PDF, 12 pages, January 1, 2027).

[Captain’s Log](docs/en/journal/README.md) · Daily notes on building Underswell, including what went wrong.

## One task, from words to commit

1. **Add your project folder.** An agent works out how to run your project. Underswell repeats the steps in a
   fresh container to check that they work.
2. **Describe the change.** Give an example like the discount above and name the test that should demonstrate it.
3. **Red.** An agent writes the test. It must fail on the original code.
4. **Green and refactor.** The agents make the test pass, then tidy up the code. At each stage Underswell runs
   the tests twice. If a test that used to pass now fails, the change stops there.
5. **Review.** Read the full change in your browser, including any changes to tests. Approve it or reject it.
6. **Land.** Press **Land** to bring the approved commit into your project.

Passing tests tell you which cases worked. For example, a total of 90 tells you little about a cart with
no discount. Before you approve, check that the tests cover the cases you care about.

## Which AI model fits your project?

Start with a bug you know well. Keep one example that reproduces it out of the task description.
That example is your independent check.

In **Operations → View assignments**, choose the provider and model for each role. You can connect
Claude Code, Codex, OpenCode and GitHub Copilot at the same time. See [how to assign models](docs/en/install.md#several-providers).

To compare two models yourself, give each the same request on a fresh copy of the same commit.
Change only the model for the role you're testing. Did the new test catch the bug before the fix?
Does your own example pass now? Compare the changes, retries, time and cost, including failed attempts.

**Where does the code go?** Underswell runs on your infrastructure. A hosted provider receives your code,
even if the model is free to try or its weights are available to download. Some free trials are temporary.
Check [OpenCode’s terms for each model](https://opencode.ai/docs/console/models/#privacy) before sending code.

**In testing.** We're trying open-weight models on our own hardware. We're also exploring how teams could
combine local and hosted models. We haven't verified the full workflow offline in 0.60.

## Meet Bosun

**You sleep. Bosun keeps the work moving.**

Give Bosun a list of changes in the web console. It breaks the work into small tasks and takes them one at
a time. By default, it lands changes that pass the checks and can be undone. It asks you about decisions
that need your judgment. Prefer to review every change? Tell it, “Ask me before landing anything.”

[Meet Bosun](docs/en/bosun.md) · [First steps with Bosun](docs/en/first-steps-bosun.md)

Bosun is free and included in the official images. Its source code is private. If you build Underswell from
this repository, it runs without Bosun, and you cannot add names to your list of models.

## What you need

- [Linux on x86_64](docs/en/install.md), [Windows 10 (22H2) or 11 with WSL2](docs/en/windows.md), or a
  [Mac with Apple silicon](docs/en/mac.md) running macOS 13 or later.
- Docker and Git. Use rootless Docker on Linux. The Windows and Mac installers set up Docker for you.
- At least 10 GiB of free disk space on Linux. The Windows and Mac guides call for 20 GB. Allow more for large projects.
- A Claude or ChatGPT account, an OpenCode key, or a GitHub Copilot account. You pay your provider for the agents' usage.

> **Before you add a project**, check its files for credentials. Underswell runs on your machine, but your
> connected AI provider receives your code. See [Open mode](#open-mode) for details.

## Install

On Linux:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

On Windows, in a normal PowerShell window:

    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

On a Mac, in Terminal:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

**First time?** [Try a small Python project in six steps](docs/en/first-steps-python.md#start-here-six-steps).
You'll see the discount example from the first failing test through to the commit in your folder.

**Already have a project?** Replace the example name and path below with your own. On a Mac, open a new
Terminal window and use a project inside your home folder.

    underswell up
    underswell login claude
    underswell project add --open my-project /path/to/my-project

`underswell up` prints a setup address. Open it to choose your password, or run `underswell enroll` in the
terminal. To use a different provider, replace the Claude login command with `underswell login codex` for
ChatGPT, `underswell login opencode` for OpenCode or `underswell login copilot` for GitHub Copilot. You can
connect more than one: all the signed-in providers work at the same time. See [your provider](docs/en/install.md#5-your-provider).

Open the web console at `http://127.0.0.1:7421/app/`. There you can also keep [your own list of models](docs/en/install.md#your-own-list-of-models).

**Already have it?** From 0.60 on, one command upgrades: `underswell upgrade`. From 0.59 or older, see
[Upgrade](docs/en/install.md#upgrade-and-go-back).

## Open mode

With `project add --open`, you can use your existing folder without choosing a language or writing a
configuration file. If the agent can't get the project running, it explains what failed or asks for help.

- **Code and credentials.** The provider you connect receives your code. The project uses any keys and
  passwords in its files.
- **External services.** By default, project containers can't reach the external servers named in your
  configuration. With `--real-services`, agents can reach those servers and make real changes there.
- **Refused turns.** When Underswell refuses an agent's turn, for example because another model answered than
  the one you asked for, nothing of that turn goes into your project.
- **Git history.** If the folder has no Git repository, Underswell creates one and makes the first commit.
  Once a change passes its checks, Underswell can commit it on the branch you added.

## Working with other people

Each person gets their own account. Everyone can invite or remove people, change settings and approve work.
Only the first account can write to Bosun. Read [how to invite someone and review activity](docs/en/people.md)
before sharing your installation.

## What it does not do yet

- Windows uses WSL2. On a Mac, Underswell runs inside its own Linux environment. We've tested Mac support on
  one machine so far. Intel Macs and other ARM computers are unsupported.
- Only one project is active at a time.
- Releases are not signed. Downloads are checked by SHA-256 and images by digest.
- Backups stay on the same machine.
- After an upgrade you can go back one release only.

## Licence

Underswell is **source available** under the Elastic License 2.0. You can use it and adapt it for your own
work. Offering it to others as a hosted or managed service needs separate permission. The exact terms are in
[LICENSE](LICENSE).

The web console and Bosun are free to use and closed source. Each has a separate licence.
See [Bosun's licence](BOSUN-LICENSE.txt) here and the console licence in each release.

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

## The Underswell DNA

People decide.<br>
Machines work.<br>
Every decision is on record.

*Our software evolves. Our DNA doesn't.*

[What the console records and what it leaves out](docs/en/people.md#who-did-what) · [hi@underswell.ai](mailto:hi@underswell.ai)
