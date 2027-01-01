# First steps with the web console: two examples in Python

[Español](../es/first-steps-python.md)

You'll ask Underswell for a change, review the code and the test, then find the approved commit in your
own folder. If this is your first time, start with the shop example. You don't need any experience with Underswell.

- **[Example A](#example-a-a-new-project)** starts with three small files. You'll add a percentage discount to a shop.
- **[Example B](#example-b-a-project-that-you-already-have)** uses your own project, Git history and tests.

## Start here: six steps

[Install Underswell](../../README.md#install) first. Then follow the six steps in order. Wait for each command to
finish before you move on.

**1. Start Underswell**

    underswell up

When it ends, its last line is an address.

**2. Make your account in the browser.** Open that address. Choose a password of at least 12 characters and write
it twice. Your username is `underswell`. Write both down.

The address works once, for one hour; `underswell up` gives a new one. If you already had an account, keep your
username and password. If you prefer the terminal: `underswell enroll`.

**3. Connect an AI provider.** Choose one provider (`claude`, `codex`, `opencode` or `copilot`). This example uses Claude.

    underswell login claude

**4. Make a small project to try it.** Copy all of it at once:

    mkdir -p ~/my-shop
    cd ~/my-shop

    cat > shop.py <<'EOF'
    def total(prices):
        return sum(prices)
    EOF

    cat > test_shop.py <<'EOF'
    from shop import total


    def test_total_adds_the_prices():
        assert total([10, 20]) == 30
    EOF

    echo pytest > requirements.txt

**5. Give it to Underswell.** It takes a few minutes. If it asks you something,
answer after the `>` sign. When you see `registered:`, press Enter and you are out.

    underswell project add --open my-shop ~/my-shop

**6. Open the console in your browser:** `http://127.0.0.1:7421/app/`

Sign in with your username and password. If you left the page of step 2 open, it moves on by itself when the project
is added.

Ready to add the discount? [Go straight to A4](#a4-ask-for-the-first-change). If you'd like to understand
what happens along the way, read on.

## The idea behind it: the test goes first

Your shop already adds up prices. What happens if a customer has a discount code? You can describe the
result you expect in one sentence. “With prices of 60 and 40 and a 10% discount, the total is 90.”

You supply the example. The agents write the test and the code. Each task in this guide follows the
three stages of **test-driven development (TDD)**.

1. **Red.** The new test must fail on the original project. If it already passes, how would you know
   whether it caught the missing discount?
2. **Green.** The agent adds the discount and the test must pass.
3. **Refactor.** The agent tidies the code while keeping the tests passing.

Underswell runs the tests itself at every stage. When you review the result, you can compare the runs and
read what the test actually checked.

## Five words to know

| Word | What it means here |
|---|---|
| Project | One folder with your code. |
| Agent | The AI that does the work. It works on a copy, inside a container. |
| Task | One change that you ask for, with a test that shows that it works. |
| Candidate | The finished change, waiting for your decision. |
| Land | Put the approved change on your branch. It is a button. |

## The providers

The provider is who runs the AI. There are four. The [install guide](install.md) explains each command.

| Command | What you need | Works with this guide |
|---|---|---|
| `underswell login claude` | A Claude account | Yes |
| `underswell login codex` | A ChatGPT account (Codex) | Yes |
| `underswell login opencode` | An OpenCode key | Yes |
| `underswell login copilot` | A GitHub Copilot account and a token | Yes |

One is enough.

**OpenCode**: choose OpenCode in the list that appears, and paste your key there. The key stays in a Docker volume
on your machine. To choose its model, see [the install guide](install.md#5-your-provider).

**GitHub Copilot**: it asks you to paste a token. The [install guide](install.md#github-copilot) shows how to make it.

You use the terminal to add a project. You do the rest in the browser.

## Open the console

It is the web page that comes with the installation ([install guide](install.md#4-the-web-console)).

1. Open this address in your browser: `http://127.0.0.1:7421/app/`
2. Choose your language, English or Español. This guide uses the English names.
3. Write your **Username** and your **Password**, the ones of step 2. Press **Sign in**.
4. Look at the menu on the left:

| Menu | What it is for |
|---|---|
| **Tasks** | Ask for a change, follow it and decide. |
| **Projects** | See your projects and talk to the agent of each one. |
| **Operations** | See the state of the installation and choose the models. |
| **Reports** | See times and results. |
| **My profile** | Change your language and the light or dark look. |

---

# Example A: a new project

You will make a very small shop: a file that adds prices. Then you will ask for a discount.

## A1. Make the folder

If you followed the six steps at the start, A1 and A2 are done: go to [A3](#a3-see-it-in-the-console).

Copy these lines into a terminal:

    mkdir -p ~/my-shop
    cd ~/my-shop

    cat > shop.py <<'EOF'
    def total(prices):
        return sum(prices)
    EOF

    cat > test_shop.py <<'EOF'
    from shop import total


    def test_total_adds_the_prices():
        assert total([10, 20]) == 30
    EOF

    echo pytest > requirements.txt

You now have three files: the program, its test, and the list of what it needs. You do not need to install
Python packages, and you do not need to run `git init`.

## A2. Give the project to Underswell

    underswell project add --open my-shop ~/my-shop

The first `my-shop` is the name that you choose: small letters, digits and hyphens. After it comes the folder.

Now wait. The agent reads the project and writes down how to run it. Then Underswell repeats those steps in a new
container to check them. With this example it took about two and a half minutes. If the agent asks something,
answer after the sign `>`. It may ask whether this is a library or an application; answer:

    It is a Python library, with no application. What runs is its tests, with pytest.

That `>` is not the terminal: what you type there goes to the agent. Once you see `registered:`, press Enter on the
empty line to leave. Only then type commands such as `underswell up` again.

It went well if you see lines like these:

    running: Underswell repeated the project's commands in a new container and they worked
    git: /home/you/my-shop had no repository; made one with one first commit
    registered: my-shop refs/heads/main 0591676... /home/you/my-shop

The last one is the important one: `registered:` means that you can create tasks.

## A3. See it in the console

1. Press **Projects** in the menu.
2. Find `my-shop`. It says **Runs**, and below, **Tasks work here**.
3. Press its name. You see the conversation with the agent and what Underswell did last.

## A4. Ask for the first change

1. Press **Tasks** in the menu.
2. Press **Create task**.
3. Under **What do you want to do?** choose **Build or fix something**.
4. You are in **Step 1 of 2**. Fill it in like this:

| Field | Write this |
|---|---|
| **Task name (optional)** | `Discount in percent` |
| **What should change?** | `Add a function total_with_discount(prices, percent) to shop.py. It returns the total of the prices minus that percent. The function total stays as it is.` |
| **How will you know it works?** | `With prices 60 and 40 and a discount of 10 percent, the result is 90.` |

5. Press **Continue to test setup**. You are in **Step 2 of 2**:

| Field | Write this |
|---|---|
| **New test file** | `test_discount.py` |
| **Required test** | `test_ten_percent_off` |

6. Under **How should this task start?** leave **Run independently**.
7. Do not open **Advanced options**.
8. Press **Create task**.

This is where TDD begins: your example, 60 and 40 with 10 percent is 90, becomes the test. You only choose its name,
and the agent writes it. In Python the name starts with
`test_`, and so does the name of the file.

## A5. Wait

The page of the task shows how it goes. You can close the browser: the work goes on. This example took about three
minutes.

| You see | What it means |
|---|---|
| **Queued** | It waits for its turn. |
| **Running** | The agents are working. |
| **Verifying** | Underswell runs the tests by itself. |
| **Needs review** | It is ready. It is your turn. |
| **Failed** | It did not pass the checks. Nothing changed in your folder. See [If the task fails](#if-the-task-fails). |

Meanwhile the three steps happen. In **Red**, `test_ten_percent_off` fails, because the function is not there yet. In
**Green**, the agent writes `total_with_discount` and the test passes. In **Refactor**, it tidies the code. If the
new test does not fail in Red, the task stops: that test would prove nothing.

### If the task fails

It can happen, and your folder is as it was: a task that fails changes nothing.

1. Press **Tasks**, then the name of the task. At the top it says **Failed**.
2. Go down to **Workflow**. Each agent is there with its result. On the last one that failed, press **View run**.
3. Read the reason, beside the result, and look for it here:

| The reason says | What happened | What to do |
|---|---|---|
| `the command for the new test ends with 0 without the change` | The new test already passed before the change. | Ask for something that is missing today, or choose another test name. |
| `the command for the new test ends with ...` | The test still fails after the change. | Ask for less, or give a clearer example with real values. |
| `broken by the change` | Tests that passed before are broken. | Say in the request what must stay as it is. |
| `Underswell could not run the test` | The project could not be prepared. | Run `underswell project open my-shop`, tell the agent what failed and wait until it ends. |
| `no candidate` | The agent did not finish its work. | Run `underswell status`. If your provider asks you to sign in again, do it. |

4. Go back to the task and press **Create a corrected task**, at the top on the right. The form opens with your former request. Change what is
   needed and create it.

Does it fail again? Make the request smaller: one function and one example. If it still does not work,
[report it](../../CONTRIBUTING.md) with the reason of that run and what `underswell version` and
`underswell status` show. Remove passwords and keys first.

**Is the list of tasks empty?** Then no task failed: step A2 did. Run `underswell project open my-shop`, answer the agent and
wait for the line `registered:`.

## A6. Read the change

1. When the task says **Needs review**, open it.
2. Press **Review candidate**.
3. Look at **Changed files**. Open each file and read its lines. Here you expect two files: `shop.py`, with the new
   function, and `test_discount.py`, with the new test.
4. Look at **Evidence**. It is the proof of the TDD: the test failed in Red and passed in Green and Refactor.
5. Look at **Acceptance criterion**. It is what you asked for. Is this what the change does?

In our run the change was this. Yours may use other words. The lines with `+` are new:

       def total(prices):
           return sum(prices)
    +
    +
    +  def total_with_discount(prices, percent):
    +      subtotal = total(prices)
    +      return subtotal - subtotal * percent / 100

    +  from shop import total_with_discount
    +
    +
    +  def test_ten_percent_off():
    +      assert total_with_discount([60, 40], 10) == 90

Three good questions before you go on:

- Does it do what I asked?
- Does it touch something that I did not ask for?
- Does the test really check it? Here it must compare with 90.

## A7. Decide

1. Press **Continue to decision**.
2. Choose **Approve candidate** or **Reject candidate**. You can write a reason, but you do not have to.
3. Press **Confirm approval** or **Confirm rejection**.

You decide once: a decision cannot be taken back. If you reject, your folder stays as it was.

## A8. Put it on your branch

Approving does not change your folder yet. The task now says **Approved · Land pending**.

1. Press **Request Land**.
2. Wait until you see **Landed**.

## A9. Find it in your folder

    cd ~/my-shop
    git log --oneline -3
    cat shop.py
    python3 -B -c "from shop import total_with_discount; print(total_with_discount([60, 40], 10))"

The last line prints 90 (or `90.0`). That is your first change.

If the new commit is not there, run `underswell status`. It says why, and which command to run. This happens, for
example, when you changed the same folder meanwhile.

---

# Example B: a project that you already have

Use your own project, or this small one. It greets people, and it has a Git history and tests.

## B1. Look at your folder first

    cd ~/greeter
    git status
    git branch --show-current

- If `git status` shows changes of yours, commit them first. Then you can always tell your work from the agent's.
- The branch that you see is the one that Underswell will work on.

If you have no project at hand, make this one:

    mkdir -p ~/greeter/src/greeter ~/greeter/tests
    cd ~/greeter

    cat > pyproject.toml <<'EOF'
    [build-system]
    requires = ["setuptools"]
    build-backend = "setuptools.build_meta"

    [project]
    name = "greeter"
    version = "0.1.0"

    [project.optional-dependencies]
    test = ["pytest"]

    [tool.setuptools.packages.find]
    where = ["src"]
    EOF

    echo 'from .text import greet' > src/greeter/__init__.py

    cat > src/greeter/text.py <<'EOF'
    def greet(name):
        return "Hello, " + name + "!"
    EOF

    cat > tests/test_text.py <<'EOF'
    from greeter import greet


    def test_greet_says_the_name():
        assert greet("Ana") == "Hello, Ana!"
    EOF

    printf '__pycache__/\n*.egg-info/\n' > .gitignore

    git init -b main .
    git add -A
    git commit -m "Start greeter"

## B2. Think of passwords and servers

Do this with every real project:

- Your code is sent to the provider that you connected.
- The keys and passwords that are in the project's files are used.
- The outside servers that the project's settings name, such as a database, are cut off. The option
  `--real-services` lets the project reach them, and then what the agent does there is real.

`greeter` has none of this.

## B3. Give the project to Underswell

    underswell project add --open greeter ~/greeter

Your files and your history stay as they are. You do not write any configuration: the agent reads
`pyproject.toml` and your tests to find out how the project runs.

A big project takes longer, because its packages have to be downloaded. You can press Ctrl-C: the work goes on. To
come back, run `underswell project status greeter`.

Wait for the line that starts with `registered:`.

## B4. One project at a time

Tasks work on one project: the last one that you added or opened. In **Projects**, it is the one that says
**Tasks work here**. To go back to the other one, run this in a terminal:

    underswell project open my-shop

For the next steps, `greeter` must be the one that says **Tasks work here**.

## B5. If you do not know the project well

You can ask before you change anything. Press **Tasks**, **Create task**, and choose **Understand the project**. It
reads the project, runs its tests and writes a report. It does not change your code. If it says
**Unavailable on this installation**, go on with the next step.

## B6. Ask for a change

Press **Tasks**, **Create task**, **Build or fix something**.

**Step 1 of 2**:

| Field | Write this |
|---|---|
| **Task name (optional)** | `Greeting in Spanish` |
| **What should change?** | `greet accepts a second, optional value: language. With "es" the greeting is in Spanish. Without it, everything stays as it is today.` |
| **How will you know it works?** | `greet("Ana", language="es") returns "¡Hola, Ana!" and greet("Ana") still returns "Hello, Ana!".` |

**Step 2 of 2**:

| Field | Write this |
|---|---|
| **New test file** | `tests/test_language.py` |
| **Required test** | `test_greets_in_spanish` |

Press **Create task**.

Two things are different from Example A:

- The path starts at the top folder of the project. Your tests are in `tests/`, so you write
  `tests/test_language.py`.
- You say what must not change. In an existing project TDD also protects what you have: the tests that you already
  had are run too. If the change breaks one of them, the
  task does not pass.

## B7. Read, decide, Land

These are the same steps as in Example A:

1. When it says **Needs review**, open the task and press **Review candidate**.
2. Read **Changed files**. Here you expect two: `src/greeter/text.py` and `tests/test_language.py`. In a project of yours, look also for changes in the tests that you already had.
3. Press **Continue to decision**, choose **Approve candidate**, and press **Confirm approval**.
4. Press **Request Land** and wait for **Landed**.
5. In your folder, run `git log --oneline -3` and `git show`.

## B8. When you make commits yourself

You can go on working in the same folder. After your own commits, tell Underswell before you create a task:

    underswell project sync

---

# Another way: talk to the agent

In **Projects**, open your project. Under **Your message to the agent**, write what you want in your own words, and
press **Send**. For example:

> Add a function goodbye(name) that returns "Goodbye, NAME!" with the name in place of NAME, and a test for it.

The agent does it and answers there. Underswell repeats the project's commands to check the work.

**This way is different: there is no approval, and the test does not have to go first.** When the work passes, Underswell saves it as a commit in your
folder. In our run it changed three files and took a minute and a half.

| Use | When |
|---|---|
| A task | You want TDD, and to read the change before it enters your project. |
| The conversation | The project does not run yet, you have a question, or it is something small. |

Two rules when you use both ways:

- If a task of this project waits for your decision, finish it first: approve and Land, or reject. A change by
  conversation moves your branch, and then Land can refuse the task.
- After a change by conversation, run `underswell project sync` before you create the next task.

---

# If something goes wrong

Nothing enters your branch from a task until you approve it and press **Request Land**. A task that fails does not
change your folder.

| You see | What to do |
|---|---|
| The project says **Does not run** | Open it in **Projects** and read the conversation. Tell the agent what is missing. |
| The project says **Asks you** | Open it and answer the question. |
| There is no line `registered:` | Run `underswell project open my-shop` with the name of your project, and read what it says. |
| The task says **Failed** | See [If the task fails](#if-the-task-fails). |
| The new test passed before the change | The function was already there, or the name is of an old test. Choose a new name. |
| **Underswell is busy with other work** | Another task is running. Your draft stays there. Try again later. |
| **The project branch changed** | Press **Use the latest base**. If you made commits, run `underswell project sync` first. |
| **Land refused** | Your branch moved meanwhile. Run `underswell project sync` and create the task again. |
| The change is not in your folder | Run `underswell status`. It shows the command to run. |
| **Too many sign-in attempts** | Wait 5 minutes. |

# How to ask well

- Ask for one thing. For something big, make several small tasks, one after the other.
- Give an example with real values: "60 and 40 with 10 percent is 90".
- Say what must stay the same.
- Choose a test name that says what it checks: `test_ten_percent_off` is better than `test_1`.

More about this in [Write a task](writing-a-task.md).

# Everything on one page

1. `underswell project add --open NAME FOLDER`, and wait for `registered:`.
2. Console: **Tasks**, **Create task**, **Build or fix something**.
3. Say what should change, and give an example of the result.
4. Choose the test file and the name of the test. **Create task**.
5. Wait for **Needs review**.
6. **Review candidate**: read all of it.
7. **Continue to decision**, **Approve candidate**, **Confirm approval**.
8. **Request Land**, and wait for **Landed**.
9. `git log` in your folder: there it is.

## Next: Bosun

To let the tasks follow one another by themselves, go on with [First steps with Bosun](first-steps-bosun.md).
