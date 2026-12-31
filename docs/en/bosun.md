# Bosun

**You sleep. Bosun keeps the work moving.**

[Español](../es/bosun.md)

> To try it step by step: [First steps with Bosun](first-steps-bosun.md).
> This page tells what its first version does.

On a ship, the bosun is the person who keeps the crew working and the deck in order while the captain decides
where to go. In Underswell you are the captain.

## What it does

You write to Bosun in the web console, in your own words, in English or Spanish:

> Add a search by name, and then let me export the list to a file.

Bosun turns that into a list of small tasks and works through it, one after the other:

1. It starts the first task. Underswell's agents write the test and the change.
2. Underswell runs the tests itself, each time twice.
3. When everything needed is proved, Bosun lands the change in your project. If something is missing, it asks you.
4. It starts the next one.

While something happens, you get one report every 30 minutes. When nothing happens, it stays quiet.

## When it asks you

Bosun does not guess about what is yours to decide. It asks, for example, when:

- a test is not proved: it was skipped, it failed only once, or it already failed before;
- a change looks like it holds a password or a key;
- a change touches what your project runs on a server by itself (its CI: GitHub Actions or GitLab);
- two tasks in a row did not work out;
- something could not be recovered afterwards.

Nothing is lost while it waits for you. Say **stop** at any moment: it starts nothing new, and what was under way
goes to its end.

## Its way of working

Bosun comes with a list of good practices, all switched on. You see them in a table, and you change them by talking.
There are no forms to fill in.

| Practice | At first | You could say |
|---|---|---|
| Starts the next task when one ends | day and night | "Stop after this task" |
| Lands by itself what is green and can be undone | yes | "Ask me before landing anything" |
| Starts again what the network cut | 1 time | "Do not try again by yourself" |
| Stops and asks after tasks put aside in a row | after 2 | "Stop after 3 tasks put aside in a row" |
| Stops a helper that takes too long | 60 minutes | The time does not change in this version |
| One report while something happens | every 30 minutes | "Report every hour" |
| Decides what can be undone, then tells you | yes | "Ask me about anything with the database" |

You can also give it a rule of your own: "Never touch the payments folder without me."
Not sure what you changed? Ask: "What did I change?" And to take a rule away, say which one: "Take away the rule of asking me before landing."

## Always on

You can make these four stricter. Nobody can switch them off, and neither can Bosun:

- Secrets are never read, shown or copied.
- Anything that cannot be recovered is asked first.
- It ends only what it started itself.
- It says what it did not check.

In the first version, three more cannot be switched off: the new test must fail before the change, all the tests run
before landing, and a failure is a failure, even if the command says that it went well.

## What the first version does not do

- It does not push to GitHub or to any other server. Your changes stay in the project on your computer.
- It sends no mail and no messages. You talk with it in the web console.
- With several people in one installation, only the first account writes to it.
- It works on its own list, one task at a time. The plans that you make in Underswell stay in your hands.
- It does not promise code without defects. It shows you what was proved, and what was not.

## What it costs

Bosun uses your own account at your provider, like every agent in Underswell. Most of its work is plain code that
uses no model: watching, counting, reporting, starting, landing. A model is used to understand what you write, and
when one of your rules needs judgment. On a quiet day it uses nothing.

## Where it comes from

Underswell was built this way. For weeks, one person said what they wanted and went to sleep, and an assistant kept
the tasks moving, checked the evidence and reported in the morning. Bosun is what we learned from that, turned into
part of the product.
