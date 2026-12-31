# Write a task

[Español](../es/writing-a-task.md)

Start with an example you can check. “A cart worth 100 should cost 90 with a 10% discount.
The total without a discount should stay the same.” The agent now has a specific change to make and a
case to preserve.

## Before the first task

This guide assumes you added your project with `underswell project add --open`. Look for a line starting
with `registered:` to confirm it worked. If the agent saved changes in your folder or you made your own
commits, run `underswell project sync` before creating the task.

## Create it

[First steps with the console](first-steps-python.md) shows every step with an example. In short:

1. Open **Tasks**, press **Create task** and choose **Build or fix something**.
2. **What should change?**: what you want. **How will you know it works?**: an example with its result.
3. Press **Continue to test setup**. **New test file**: the file for the test. **Required test**: the name of the test.
4. Leave **Run independently** and press **Create task**.

## A request that works

Ask for one change at a time. Include the inputs, the expected result and what should stay the same.
If you know which files the agent should read first, name them. Split larger requests into separate tasks
and include the context each task needs.

## The test's name

Choose a new test that doesn't pass yet. It can go in a new file or an existing one. For the cart example,
the two fields might look like this.

| Field | Example |
|---|---|
| Path from the project root | `tests/test_cart.py` |
| Test name as your test runner displays it | `test_total_with_discount` |

In the simple console, put both values on one line in **Product input**.

    {"version":1,"language":"open","required_test":"tests/test_cart.py::test_total_with_discount"}

## What happens

1. **Red.** The agent writes the test, which must fail. Of the existing files, only the named test file may
   change at this stage. The agent can also add new files.
2. **Green.** The agent makes the test pass.
3. **Refactor.** The agent tidies up the code.

Underswell runs the tests twice. When you see **Needs review**, select **Review candidate** and read the
entire change. **Check the other test files listed under Evidence.** The second and third stages can change
them too.

Select **Continue to decision** to approve or reject the change. Giving a reason is optional. If you approve,
select **Request Land**.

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
