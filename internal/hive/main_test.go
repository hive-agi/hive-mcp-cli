package hive

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/hive-agi/hive-mcp-cli/internal/selfupdate"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
)

type latestAt struct {
	tag   string
	calls int
}

func (l *latestAt) Latest(context.Context) (string, bool) { l.calls++; return l.tag, true }

// stamp makes this test binary report a release, as a stamped build does.
func stamp(t *testing.T, v string) {
	old := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = old })
}

func humanEnv(vars map[string]string) selfupdate.Env {
	return selfupdate.Env{Getenv: func(k string) string { return vars[k] }, StderrTTY: true}
}

func quietStdout(t *testing.T) {
	devnull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = devnull
	t.Cleanup(func() { os.Stdout = old; devnull.Close() })
}

func TestRunPrintsTheNoticeOnStderrAfterTheCommand(t *testing.T) {
	stamp(t, "v0.5.0")
	quietStdout(t)
	var stderr bytes.Buffer
	if code := run([]string{"help"}, &stderr, humanEnv(nil), &latestAt{tag: "v0.6.0"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got, want := stderr.String(), "hive v0.5.0 is behind v0.6.0: hive update --self\n"; got != want {
		t.Fatalf("stderr %q, want %q", got, want)
	}
}

func TestRunIsSilentWhereItMustBe(t *testing.T) {
	stamp(t, "v0.5.0")
	quietStdout(t)
	cases := map[string]selfupdate.Env{
		"not a tty": {Getenv: func(string) string { return "" }},
		"CI":        humanEnv(map[string]string{"CI": "1"}),
		"opt out":   humanEnv(map[string]string{selfupdate.NoCheckEnv: "1"}),
		"mcp":       {Getenv: func(string) string { return "" }, StderrTTY: true, MCP: true},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer
			l := &latestAt{tag: "v0.6.0"}
			run([]string{"help"}, &stderr, env, l)
			if stderr.Len() != 0 || l.calls != 0 {
				t.Fatalf("stderr %q, checks %d", stderr.String(), l.calls)
			}
		})
	}
}

func TestRunNeverNagsADevBuild(t *testing.T) {
	stamp(t, "dev")
	quietStdout(t)
	var stderr bytes.Buffer
	run([]string{"help"}, &stderr, humanEnv(nil), &latestAt{tag: "v0.6.0"})
	if stderr.Len() != 0 {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestRunReturnsOneOnAFailedCommand(t *testing.T) {
	stamp(t, "v0.6.0")
	quietStdout(t)
	var stderr bytes.Buffer
	if code := run([]string{"update", "--bogus"}, &stderr, humanEnv(nil), &latestAt{tag: "v0.6.0"}); code != 1 {
		t.Fatalf("exit %d", code)
	}
}
