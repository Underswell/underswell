# Install Underswell on Linux

[Español](../es/install.md)

You'll install Underswell, create your account and connect an AI provider. Once you've added a project,
you can [ask for your first change](writing-a-task.md) in the browser.

Using [Windows](windows.md) or a [Mac](mac.md)? Follow the installer guide for your system instead.

## Before you start

- Linux on x86_64.
- Docker Engine in rootless mode for your account, with the compose plugin 2.20 or newer, the buildx plugin and
  the containerd image store (the default of a new installation of Docker 29). Check:

      docker info --format '{{json .SecurityOptions}}'
      docker compose version
      docker buildx version

  The first must name rootless. Guide: https://docs.docker.com/engine/security/rootless/
- git, curl, sha256sum and tar.
- 10 GiB of free disk space where Docker keeps its data, and the port 127.0.0.1:7421 free.
- An account at Claude or ChatGPT, or an OpenCode key, and a browser.
- To have Underswell back after a reboot without signing in:

      loginctl enable-linger "$USER"

## 1. Install the command

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

It downloads the release over https, refuses a file whose SHA-256 is not the listed one, places it in
`~/.local/share/underswell/releases/VERSION/` and, on a machine without the command, links
`~/.local/bin/underswell` to it. It needs no root. If `~/.local/bin` is not in your PATH, add it.

The SHA-256 check shows that the files are the ones the release lists, not who made them: there is no signature
yet.

## 2. Start

    underswell up

It checks the machine, downloads the images and, on a new machine, creates the storage, the secrets (in a Docker
volume) and the database. It prints one line per check. Run it again whenever you like: it creates nothing twice
and keeps your data.

## 3. Your account

If you haven't added a project yet, look at the last line of `underswell up`. Open that address in your
browser and choose a password of at least 12 characters. Your username is `underswell`. The page walks
you through the remaining steps of connecting a provider and adding a project.

- **Link expired?** It works once and expires after an hour. Run `underswell up` again to get a new one.
- **Prefer the terminal?** Run `underswell enroll` and enter your new password twice.
- **Already have an account?** Keep your existing username and password. Leave the TOTP field blank at sign-in.

Sessions expire after 24 hours of inactivity or 7 days in total. To end yours sooner, choose **Sign out**.
Other people can [join with their own accounts](people.md).

## 4. The web console

Once you run `underswell up`, you can open `http://127.0.0.1:7421/app/` even before adding a project.
The installer includes the console, which has its own licence. Running `underswell upgrade` also updates
the bundled console. Run `underswell console` without arguments to see which console you're using.

A release that brings no console has a simple one in English at `http://127.0.0.1:7421/console/sign-in`. These
guides show the web console.

To place another build yourself, unpack it in a folder and use its digest. One that you placed stays when you
upgrade.

    underswell console /path/to/that/folder sha256:DIGEST
    underswell down
    underswell up

## 5. Your provider

Choose **one** of these commands. Use `codex` for ChatGPT.

    underswell login claude
    underswell login codex
    underswell login opencode

The first time, the provider's own command line is downloaded and checked (some minutes). Then
its own sign-in runs: it shows an address that you open in your browser. The session stays in a Docker volume on
your machine; Underswell never sees your password.

`underswell login opencode` asks for your OpenCode key: choose OpenCode in its list and paste the key there.
Projects added with `--open` work with it as with Claude or Codex. To choose OpenCode's model, open
**Operations**, **View assignments** in the web console, set the provider and the model
(`opencode/claude-sonnet-5-5`) of each role, and save.

Underswell uses two providers at most. With Claude and Codex both connected, OpenCode is left out.

## 6. Your project

    underswell project add --open my-project /path/to/my-project

Underswell copies the folder into a Docker image and an agent gets the project running there. When it asks a
question, answer at the `>` prompt, or with `underswell project say my-project "..."`. An empty line ends.

- `underswell project open NAME` goes on with the work.
- `underswell project run NAME` starts the project; `stop` stops it; `status` shows its job.
- `--real-services` lets the project's containers reach the outside servers that its settings name. Without it
  they are cut off.
- The keys in your project's files are used.

See [Write a task](writing-a-task.md) next. To run the project's commands on another computer, see
[Prepare a machine](prepare-a-machine.md).

## A server without a screen

The console listens only on the server itself. From your computer:

    ssh -N -L 7421:127.0.0.1:7421 you@server

Then open `http://127.0.0.1:7421/app/`. Write `127.0.0.1`, not `localhost`, and keep both numbers
equal.

A second installation on the same computer (another account) needs another port before its first
`underswell up`: `underswell port 7431`.

## Status, stop, sync

    underswell status            what runs, the providers, the project, and the next step
    underswell down              stops; removes nothing
    underswell up                starts again
    underswell project sync      brings the commits of your folder into Underswell's copy
    underswell project deliver   brings a landed commit to your folder by hand

A change you approve and land is brought to your folder by itself, by fast-forward only. When that is not safe
(changed files, commits of your own), nothing is touched and `underswell status` shows the command to run.

## Upgrade and go back

Run the newer release's install command first. Replace `VERSION` with the version you want.
Run the check first and review the result before you upgrade.

    underswell upgrade --check VERSION
    underswell upgrade VERSION

The check only downloads and builds what it needs. The upgrade gives a running task up to 540 seconds
to finish, stops the application, makes a backup, updates the database, switches the command to the new
version and starts the application again. If the upgrade stops, follow the instructions on screen.
Run `underswell upgrade` without a version to resume.

To return to the previous release, run the following command.

    underswell rollback

**If you've landed a commit since upgrading**, the rollback stops. With `rollback --after-landing`, the
rollback proceeds and the database loses the record of that Land. The commit stays in your repository.

## When something stops

| You see | Do this |
|---|---|
| STOP rootless: docker could not be run | Install Docker Engine with its rootless mode. |
| STOP rootless: no daemon answers | `systemctl --user start docker` |
| STOP rootless: the daemon is not rootless | Set up rootless Docker, or unset DOCKER_HOST. |
| STOP compose | Install or update the Docker compose plugin (2.20 or newer). |
| STOP port | Stop the program on that port (`ss -ltnp` names it), or choose another with `underswell port PORT`. |
| STOP disk | Free space: at least 10 GiB. |
| warn linger | `loginctl enable-linger "$USER"` |
| no provider is connected | `underswell login claude`, `underswell login codex` or `underswell login opencode` |

## Clean start: remove it

> **This deletes the installation and its data.** Your own project folder stays intact.

The removal includes the database, Underswell's copy of your project and your provider sessions.

Put your project's name in place of NAME and paste the whole block, parentheses included. It first lists what it is
about to remove, and goes on only when you type yes. It stops at the first command that fails.

    (
      set -eo pipefail
      unset IFS
      trap '[ $? = 0 ] || echo "the clean start stopped at the command that failed: the rest was not removed; fix it and run the block again"' EXIT
      host=$(printenv DOCKER_HOST || true)
      [ -n "$host" ] || host="unix:///run/user/$(id -u)/docker.sock"
      unset DOCKER_CONTEXT
      export DOCKER_HOST="$host"
      state=$(printenv XDG_STATE_HOME || true)
      [ -n "$state" ] || state="$HOME/.local/state"
      list() {
        set -e
        docker ps -a --filter label=com.docker.compose.project=uwinstall --no-trunc --format '  container {{.ID}} {{.Names}}'
        docker ps -a --filter label=uw.role=open-job --filter status=exited --filter status=created --filter status=dead --no-trunc --format '  container {{.ID}} {{.Names}} (finished job)'
        have=" $(docker volume ls -q | tr '\n' ' ') "
        for volume in $(echo "uw-secrets uw-pgsecret uw-pgdata uw-backups uw-claude-session uw-codex-session
          uw-claude-session-2 uw-codex-session-2 uw-opencode-session uw-opencode-session-2
          uw-machines uw-source-secrets uw-project-NAME-repository uw-upgrades"); do
          case "$have" in *" $volume "*)
            made=$(docker volume inspect --format '{{.CreatedAt}}' "$volume")
            echo "  volume $volume (made $made)" ;;
          esac
        done
      }
      listed=$(list)
      echo "the clean start removes for good, on $DOCKER_HOST:"
      echo "$listed"
      echo "  the directory $state/underswell"
      echo "Everything in this list goes for good. A name that is not Underswell's must be looked at first."
      echo "To remove everything in the list, type yes and press Enter; anything else removes nothing."
      IFS= read -r answer < /dev/tty || answer=
      if [ "$answer" != yes ]; then
        echo "nothing was removed: the answer was not yes, or there is no terminal to ask at"
        exit 0
      fi
      again=$(list)
      if [ "$again" != "$listed" ]; then
        echo "nothing was removed: something changed meanwhile; run the block again"
        exit 0
      fi
      underswell down
      echo "$listed" | awk '$1 == "container" { print $2 }' | xargs -r docker rm
      echo "$listed" | awk '$1 == "volume" { print $2 }' | xargs -r docker volume rm -f
      rm -rf "$state/underswell"
      echo "done: the containers of Underswell itself, the volumes named in this block and $state/underswell are removed; still there:"
      docker ps -a --filter name=uw- --format "container {{.Names}}"
      docker volume ls --filter name=uw- --format "volume {{.Name}}"
      echo "to remove one that is yours: docker -H $DOCKER_HOST rm -f NAME, or docker -H $DOCKER_HOST volume rm NAME"
    )

The images and containers of your projects stay until you remove them. List them and remove only what is yours:

    docker ps -a --filter label=uw.role=open
    docker image ls --filter label=uw.open.project

A project added again from the same folder may go on from its image, conversation included. To start from nothing,
remove all of that project's images first.

The block also keeps the copies of machine keys (`uw-open-on-...`); its last list shows them. The program files are in
`~/.local/share/underswell/`, and `~/.local/bin/underswell` links there.

## Limits

Linux on x86_64 (Windows through WSL2), and a Mac with an Apple chip, where it runs in a Linux of its own: the Mac
is new and has been tried on one machine only. Macs with an Intel chip and other ARM computers are not supported.
One project active at a time. Going back works for one release only. No signature yet. Backups stay on the same machine.
