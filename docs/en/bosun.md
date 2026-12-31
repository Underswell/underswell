# Bosun

**You sleep. Bosun keeps the work moving.**

[Español](../es/bosun.md)

On a ship, the captain sets the course. The bosun keeps the crew working and the deck in order.
In Underswell, you decide where the project goes. Bosun keeps track of the next task, checks the results
and comes back to you when a decision needs your attention.

This guide covers the first version of Bosun. To try it on a small project, follow
[First steps with Bosun](first-steps-bosun.md).

## What it does

You write to Bosun in the web console, in your own words, in English or Spanish:

> Add a search by name, and then let me export the list to a file.

Bosun splits this request into two tasks. It starts with the search. Underswell's agents write the test and
implement the change. Underswell runs the tests twice at each stage. If the checks pass and the change can
be undone, Bosun lands it by default. Then it moves on to the export.

You'll get a report every 30 minutes while work is underway. When there's nothing to report, Bosun stays quiet.

## When it asks you

Bosun pauses for your input if evidence is missing or a decision needs your judgment. Here are a few examples.

- the new test was skipped, failed only once or was already failing,
- a change appears to contain a password or key,
- a change affects your continuous integration (CI) configuration in GitHub Actions or GitLab,
- two tasks in a row were unsuccessful, or
- an action can't be undone.

Bosun keeps your list while it waits. Say **stop** at any time to let the current task finish without starting
another one.

## Its way of working

Bosun comes with a list of good practices, all switched on. You see them in a table, and you change them by talking.
There are no forms to fill in.

| Practice | Default | You could say |
|---|---|---|
| Starts the next task when one ends | day and night | "Stop after this task" |
| Lands by itself what is green and can be undone | yes | "Ask me before landing anything" |
| Retries a task after a network interruption | once | "Do not try again by yourself" |
| Stops and asks after tasks put aside in a row | after 2 | "Stop after 3 tasks put aside in a row" |
| Stops a helper that takes too long | 60 minutes | The time does not change in this version |
| Reports while work is underway | every 30 minutes | "Report every hour" |
| Decides what can be undone, then tells you | yes | "Ask me about anything with the database" |

You can also give it a rule of your own: "Never touch the payments folder without me."
Not sure what you changed? Ask: "What did I change?" And to take a rule away, say which one: "Take away the rule of asking me before landing."

## Always on

You can make these four stricter. Nobody can switch them off, and neither can Bosun:

- Secrets are never read, shown or copied.
- Bosun asks before taking an irreversible action.
- Bosun only stops work it started itself.
- Bosun tells you what it did not check.

The first version also enforces three rules for tests.

1. The new test must fail before the change.
2. The full test suite must run before Land.
3. A failed test still counts as a failure even if the command reports success.

## What the first version does not do

- It does not push to GitHub or to any other server. Your changes stay in the project on your computer.
- It sends no mail and no messages. You talk with it in the web console.
- With several people in one installation, only the first account writes to it.
- It works on its own list, one task at a time. The plans that you make in Underswell stay in your hands.
- It does not promise code without defects. It shows you what was proved, and what was not.

## What it costs

Like the other agents, Bosun uses your account with your provider. Monitoring, counting, reporting, starting
tasks and landing changes all run without a model. Bosun calls a model to understand your messages or interpret
a rule that calls for judgment. On a quiet day it uses no tokens.

## Where it comes from

For weeks, the person building Underswell would describe the next changes before going to sleep. Overnight,
an assistant kept the tasks moving and checked the evidence. By morning, there was a report to read.
That's how we learned which decisions could wait until morning and which ones needed a question. We built
those lessons into Bosun.
