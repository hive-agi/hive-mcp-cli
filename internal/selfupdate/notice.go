// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package selfupdate

import (
	"context"
	"fmt"
	"strings"
)

// NoCheckEnv turns the notice off when set to anything but "", "0" or "false".
const NoCheckEnv = "HIVE_NO_UPDATE_CHECK"

// UpdateCommand is what the notice tells the user to run.
const UpdateCommand = "hive update --self"

// Env is what decides whether a notice may be printed at all.
type Env struct {
	Getenv func(string) string
	// StderrTTY is true when stderr is a terminal a human reads.
	StderrTTY bool
	// MCP is true when the process serves MCP over stdio. A byte on the wrong
	// stream there corrupts the protocol, so nothing is ever printed.
	MCP bool
}

// Silenced names the reason a notice must not be printed, or "" when one may
// be. args are the command-line arguments after the program name.
func Silenced(env Env, args []string) string {
	get := env.Getenv
	if get == nil {
		get = func(string) string { return "" }
	}
	switch {
	case env.MCP:
		return "mcp"
	case truthy(get(NoCheckEnv)):
		return NoCheckEnv
	case get("CI") != "":
		return "CI"
	case get("COMP_LINE") != "":
		return "completion"
	case !env.StderrTTY:
		return "stderr is not a terminal"
	case selfUpdating(args):
		return "already updating"
	}
	return ""
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}

// selfUpdating: `hive update --self` reports the versions itself.
func selfUpdating(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "update", "up-to-date", "upgrade":
	default:
		return false
	}
	for _, a := range args[1:] {
		if a == "--self" || a == "-s" {
			return true
		}
	}
	return false
}

// Notice is the one line printed when current is an older release than
// latest, else "".
func Notice(current, latest string) string {
	if !Behind(current, latest) {
		return ""
	}
	return fmt.Sprintf("hive %s is behind %s: %s", Tag(current), Tag(latest), UpdateCommand)
}

// Latester is the part of Checker a notice needs.
type Latester interface {
	Latest(ctx context.Context) (string, bool)
}

// Start begins the check alongside the command and returns the function that
// collects the line once the command is done. The collector waits no longer
// than ctx allows, and answers "" whenever the notice is silenced, the build
// is not a comparable release, or the check did not answer.
func Start(ctx context.Context, l Latester, current string, env Env, args []string) func() string {
	none := func() string { return "" }
	if l == nil || Silenced(env, args) != "" || !Comparable(current) {
		return none
	}
	ch := make(chan string, 1)
	go func() {
		latest, ok := l.Latest(ctx)
		if !ok {
			ch <- ""
			return
		}
		ch <- Notice(current, latest)
	}()
	return func() string {
		select {
		case line := <-ch:
			return line
		case <-ctx.Done():
			return ""
		}
	}
}
