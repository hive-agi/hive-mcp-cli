package hive

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/BuddhiLW/bonzai"
	"github.com/hive-agi/hive-mcp-cli/internal/selfupdate"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
	"golang.org/x/term"
)

// noticeWait is how long a finished command waits for a check that is still
// running. The check itself gives up after selfupdate.CheckTimeout; a command
// slower than that already has its answer.
const noticeWait = 300 * time.Millisecond

// Main runs the hive command line and exits. It is Cmd.Exec plus one thing
// Exec cannot do, since Exec exits inside: after a command a human ran, it
// prints one stderr line when this binary is an older release than the latest.
//
// hive-setup-mcp never comes through here. It serves MCP over stdio by calling
// each command's Do directly, so no notice can reach the protocol stream.
func Main() {
	args := os.Args[1:]
	// Self-completion and multicall names (hive-detect) belong to Exec.
	if os.Getenv("COMP_LINE") != "" || filepath.Base(os.Args[0]) != Cmd.Name {
		Cmd.Exec()
		return
	}
	// Exec turns a panic into a logged line and exit 1 unless DEBUG is set;
	// keep that behaviour on this path.
	if !bonzai.AllowPanic {
		defer func() {
			if r := recover(); r != nil {
				log.Println(r)
				os.Exit(1)
			}
		}()
	}
	os.Exit(run(args, os.Stderr, noticeEnv(), selfupdate.NewChecker()))
}

func noticeEnv() selfupdate.Env {
	return selfupdate.Env{
		Getenv:    os.Getenv,
		StderrTTY: term.IsTerminal(int(os.Stderr.Fd())),
	}
}

// run executes args against Cmd with the notice check running alongside, and
// returns the exit status Exec would have used.
func run(args []string, stderr io.Writer, env selfupdate.Env, l selfupdate.Latester) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collect := selfupdate.Start(ctx, l, version.String(), env, args)

	log.SetFlags(0)
	err := Cmd.Run(args...)

	wait, stop := context.WithTimeout(ctx, noticeWait)
	defer stop()
	if line := collectBy(wait, collect); line != "" {
		fmt.Fprintln(stderr, line)
	}
	if err != nil {
		log.Println(err)
		return 1
	}
	return 0
}

// collectBy waits for collect until ctx ends.
func collectBy(ctx context.Context, collect func() string) string {
	ch := make(chan string, 1)
	go func() { ch <- collect() }()
	select {
	case line := <-ch:
		return line
	case <-ctx.Done():
		return ""
	}
}
