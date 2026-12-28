# Write a task

[Español](../es/writing-a-task.md)

This page is about a project added with `underswell project add --open`.

## Before the first task

The project must be registered: the command prints a line that begins with `registered:`. If the agent saved
changes in your folder, or you made commits yourself, run `underswell project sync`.

## Create it

[First steps with the console](first-steps-python.md) shows every step with an example. In short:

1. Open **Tasks**, press **Create task** and choose **Build or fix something**.
2. **What should change?**: what you want. **How will you know it works?**: an example with its result.
3. Press **Continue to test setup**. **New test file**: the file for the test. **Required test**: the name of the test.
4. Leave **Run independently** and press **Create task**.

## A request that works

- Ask for one thing. Split large work into several tasks, one after the other.
- Say what should happen, with an example: "A cart of 100 with a 10 percent code costs 90."
- Say what must not change.
- Name the files to read first, if you know them.
- Write everything the agent needs. It does not know what you have in mind.

## The test's name

The console asks for two things: the path of the test file and the name of the test.

- The path starts at the top folder of the project.
- The name is that of one test, as your test tool shows it.
- It is a test that does not pass yet: a new one. It may go in a new file or in a file you already have.

In the simple console the two go in one line, in the field **Product input**:

    {"version":1,"language":"open","required_test":"tests/test_cart.py::test_total_with_discount"}

## What happens

The task has three steps. The first writes the test; only that file may change, and new files may be added. It
must fail. The second makes it pass. The third tidies the code. Underswell runs the tests itself and then runs
them a second time. When the task says **Needs review**, press **Review candidate** and read the whole change. Then
**Continue to decision**, approve or reject it, and press **Request Land**. The reason is optional.

The second and third steps may change other test files. **Evidence** names them; read those changes with care.

## Refusals and what to do

A task is never edited. To correct one, write a new task. The two consoles may word a message a little differently.

| You see | What it means | What to do |
|---|---|---|
| The product refuses the product_input; no task was created. | The line of the simple console is wrong. | Check the three fields, the quotes and the `::`. |
| An attempt is already open. | Another task is running. | Wait until it ends, then create yours. |
| The target ref is not at the base commit; no attempt was opened. | The branch moved. | Leave Base commit empty and create it again. If you made commits, run `underswell project sync` first. |
| the command for the new test ends with 0 without the change | The test already passes, or the command does not run it. | Ask for behaviour that is missing today, and check the test's name. |
| there is no file ... with the new test | The first step did not write that file. | Check the path. Say in the instruction where the test goes. |
| only ... may change for the new test | The first step changed other files. | Write the request again and say to write only the test first. |
| Underswell could not run the test | A preparation step or the test command failed. The message shows the last lines. | Run `underswell project open NAME`, tell the agent what failed, then create a new task. |
| the command for the new test ends with ... | The test still fails after the change. | Make the request smaller or clearer. |
| every matching case ... as skipped | The test was skipped. | Say what it needs, or name another test. |
| broken by the change | Tests that passed before now fail. | Say in the new request what must keep working. |
| the second run did not agree | Two runs of the same code gave different results. | Look for a test that depends on time, order, network or old data. |
| a submodule may not change | The change touched a Git submodule. | Make that change yourself. |
| the review is incomplete | The diff cannot be shown whole, for example because it is too large. | Split the work. |
| the final attempt did not succeed | The agent's run failed. The run page says why. | Read it, then write a new task. |
| the final attempt has no verdict | The check has not finished. | Wait. If it stays like this, report it. |
| Refused: ... (observed ...) at Land | The branch moved since the task started. | Run `underswell project sync`, then create the task again. |
| Too many sign-in attempts; wait 5 minutes. | Too many wrong sign-ins. | Wait 5 minutes. |
