// Command uw-toolserver is the entrypoint of the uw-sandbox image. All of its logic is
// in internal/toolserver, which has the tests; this file only reads the command line.
//
//	uw-toolserver serve <sock> [--write=<path>]...
//	                             listen on <sock> and answer only UID 10001 in GID 10100, serving the
//	                             agent's worktree tools at /work; write_file only inside the given
//	                             write paths (none: anywhere)
//	uw-toolserver serve <sock> --open
//	                             the same for an open attempt: the run tool and the file tools
//	                             on the project's folder /project (internal/openrun)
//	uw-toolserver serve <sock> --open --work
//	                             for a task: /work is laid over /project first, and commit takes the changes
//	                             back to /work (internal/openlay)
//	uw-toolserver serve <sock> --desk
//	                             for a turn of Bosun: the facts to read and one answer to write (toolserver.Desk)
//	uw-toolserver probe <sock>   connect once, ping, and print the answer (the end-to-end
//	                             tests run it as other users to show the server refuses them)
package main

import (
	"fmt"
	"os"
	"strings"

	"underswell/internal/devtools"
	"underswell/internal/openlay"
	"underswell/internal/openrun"
	"underswell/internal/toolserver"
)

// worktree is where the attempt's repository is mounted in the sandbox.
const worktree = "/work"

// An open attempt's project folder, and where the whole output of each of its runs is kept.
const projectDir, runLogs = "/project", "/tmp/uw-run"

// gitIdentity is the part of the environment the commit tool passes to git: the author
// and committer identity the engine gave the container, and nothing else.
func gitIdentity(environ []string) []string {
	var keep []string
	for _, kv := range environ {
		if strings.HasPrefix(kv, "GIT_AUTHOR_") || strings.HasPrefix(kv, "GIT_COMMITTER_") {
			keep = append(keep, kv)
		}
	}
	return keep
}

func main() {
	cmd, err := toolserver.ParseCommand(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "uw-toolserver: %v\n", err)
		os.Exit(2)
	}
	switch sock := cmd.Sock; cmd.Name {
	case "serve":
		l, err := toolserver.Listen(sock)
		if err != nil {
			fmt.Fprintf(os.Stderr, "listen: %v\n", err)
			os.Exit(1)
		}
		srv := &toolserver.Server{Policy: toolserver.SandboxPolicy, Peer: toolserver.PeerCred, Log: os.Stderr, Open: cmd.Open}
		if cmd.Desk {
			srv.Open, srv.Tools = true, toolserver.NewDesk() // the open mode's names, two calls behind them
			fmt.Fprintf(os.Stderr, "tool-server listening on %s as uid=%d gid=%d, the desk\n", sock, os.Getuid(), os.Getgid())
		} else if cmd.Open {
			if srv.Tools, err = openTools(cmd.Work); err != nil {
				fmt.Fprintf(os.Stderr, "tools: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "tool-server listening on %s as uid=%d gid=%d, open tools on %s\n", sock, os.Getuid(), os.Getgid(), projectDir)
		} else {
			srv.Tools = closedTools(sock, cmd.Writes)
		}
		fmt.Fprintf(os.Stderr, "serve: %v\n", srv.Serve(l))
		os.Exit(1)
	case "probe":
		answer, err := toolserver.Probe(sock)
		if err != nil {
			fmt.Fprintf(os.Stderr, "probe: uid=%d gid=%d: %v\n", os.Getuid(), os.Getgid(), err)
			os.Exit(1)
		}
		fmt.Printf("uid=%d gid=%d answer=%s\n", os.Getuid(), os.Getgid(), answer)
	}
}

// openTools are the tools on the project folder; a task's have its work tree laid over it, and commit.
func openTools(task bool) (*openrun.Tools, error) {
	tools, err := openrun.New(projectDir, runLogs)
	if err != nil || !task {
		return tools, err
	}
	carry, notes, err := openlay.Dirs{Work: worktree, Project: projectDir, State: "/uw"}.Open()
	if err != nil {
		return nil, err
	}
	for _, note := range notes {
		fmt.Fprintln(os.Stderr, note)
	}
	tools.Commit = carry.Commit
	return tools, nil
}

// closedTools are the worktree tools of a closed attempt; it ends the process when they cannot be had.
func closedTools(sock string, writes []string) *devtools.Tools {
	tools, err := devtools.New(worktree, gitIdentity(os.Environ()))
	if err == nil {
		err = tools.Confine(writes)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "tools: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "tool-server listening on %s as uid=%d gid=%d, base commit %s\n", sock, os.Getuid(), os.Getgid(), tools.Base())
	if writes != nil {
		fmt.Fprintf(os.Stderr, "tool-server write paths %q\n", writes)
	}
	return tools
}
