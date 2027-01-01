# First steps with Bosun

[Español](../es/first-steps-bosun.md)

In [First steps with the web console](first-steps-python.md), you asked for one change and reviewed it
yourself. Now you'll ask Bosun for two changes in one message and check both commits in `my-shop`.
There's nothing else to install. On a shared installation, use the first account to write to Bosun.

## What Bosun is

Bosun works through your list one task at a time. You can close your browser and come back to the report.

- **By default**, Bosun starts the next task, checks the change and lands it if the checks pass and the change
  can be undone. You'll get a report every 30 minutes while work is underway.
- **Before an irreversible action**, Bosun always asks you. It never reads, displays or copies your passwords.

## Start here: six steps

Follow the steps in order. The sample messages are ready to copy.

**1. Open the page.** Go to `http://127.0.0.1:7421/app/`, sign in and press **Bosun** in the menu on the left.

*You see:* a conversation and, under it, a box that says where to tell Bosun what to do or how to work.

**2. Say hello.** Type this and press Enter:

    What shall we do?

*You see:* Bosun answers. The words may vary.

**3. Ask for two small changes in one message.** Copy it all together:

    Add to shop.py a function count(prices) that returns how many prices there are, with the new test test_count.py::test_count_gives_how_many_prices. Then add a function cheapest(prices) that returns the lowest price, with the new test test_cheapest.py::test_cheapest_gives_the_lowest_price.

*You see:* a short answer and, for each task it noted, a line that starts with `Added to the list:`.

**4. Watch it do them, one after the other.** You do not press anything. The top of the page shows what it works on.
You may close the browser: the work goes on.

*You see:* first one task **Working** and, when it ends, the other one starts.

**5. Read its report.** It is under the latest report, with three columns: work, state and result.

*You see:* each task **Landed**, with a result such as `31 passed` (the number depends on your tests). You may also see
`Not checked: disk (not read in this version).` That is how Bosun tells you what it did not check.

**6. See the change in your folder.** In the terminal:

    cd ~/my-shop
    git log --oneline -5
    cat shop.py

*You see:* the new commits, and the functions `count` and `cheapest` in `shop.py`.

If they are not there, run `underswell status`: it says why and which command to run.

## Seven sentences to try

Type one at a time in the conversation.

| Type | What happens |
|---|---|
| `Report every hour.` | It asks whether to write it down. With `yes`, the report goes from every 30 minutes to every hour. |
| `Ask me before landing anything.` | From then on it leaves each change ready and waits. You approve or reject it on the page of that task. |
| `Take away the rule of asking me before landing.` | It asks whether to write it down. With `yes`, it lands by itself again. |
| `Never touch the payments folder without asking me.` | It writes down a rule of yours. |
| `What did I change?` | It tells you which rules you changed. |
| `stop` and then `go on` | It starts and lands nothing until you say to go on. |
| `What waits for me?` | It tells you what is yours to do. Look also at the box of what waits for your answer: every question is there. |

When Bosun writes down a change of a rule, a line that starts with `Written:` shows under its answer.
To take away or change a rule, say which one. If you only say `Put it back as it was.`, it asks what you mean.

## When it asks you something

The question shows in the conversation and in the box of what waits for your answer. Answer `yes` or `no`, or explain
in your own words. While it waits, nothing is lost.

If it puts a task aside, the question looks like this:

> I put "..." aside: (the reason). Shall I write the task again? With "yes" I write it again as a new task at the end of
> the list; "no" leaves it. You can see what happened in the console.

## Stopping it

Type only this word:

    stop

*You see:* `I hold: I start nothing and land nothing until you say to go on.`

What happens to the work?

- A task that is already running is **not cut**: it goes to its end.
- It starts no new task and lands nothing new.
- A landing that was already being written is not interrupted.
- The list is kept.

To continue, type `go on`.

## If something goes wrong

**"Not written yet: I asked you first."** It did not get all of your message and does not guess. For example:

> Your message does not say all of this, so I ask first. Shall I write it?

Read the rule it shows. If it is the one you want, answer `yes`. If not, answer `no` and write it again.

**"I did not manage to answer: the answer was not in the form that was asked for. Nothing was changed."** Write the
message again, shorter and with one thing only.

**"I got no answer for this message and its attempts are used up. Look at the sign-in and the limit of the role
"sounder", then write again. Nothing was changed."** The AI did not answer. Check that your account is still connected
(`underswell login claude`, `codex`, `opencode` or `copilot`) and that you have not reached your plan's limit. Then write again.

**"I see no record here of anything landed, so I can't tell you what landed last."** It does not have the fact and says
so. Look at the latest report, or run `git log --oneline -5` in your folder.

## All on one page

1. `http://127.0.0.1:7421/app/`, menu **Bosun**.
2. Write what you want, with an example or the name of the test. It may be several things in one message.
3. The tasks run one after the other.
4. Read the latest report.
5. `cd ~/my-shop` and `git log`: there it is.
6. `stop` holds it; `go on` continues.
7. If it asks, answer `yes` or `no`.
8. To change the way it works, tell it.
