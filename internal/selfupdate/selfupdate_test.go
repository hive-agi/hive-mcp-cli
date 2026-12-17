package selfupdate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- fakes -------------------------------------------------------------------

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

// fakeHTTP answers each URL from a table and counts the requests.
type fakeHTTP struct {
	mu    sync.Mutex
	calls int
	// answer returns status, Location header and body for a URL.
	answer func(url string) (int, string, string, error)
}

func (f *fakeHTTP) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	status, loc, body, err := f.answer(req.URL.String())
	if err != nil {
		return nil, err
	}
	h := http.Header{}
	if loc != "" {
		h.Set("Location", loc)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func redirectTo(tag string) *fakeHTTP {
	return &fakeHTTP{answer: func(string) (int, string, string, error) {
		return http.StatusFound, "https://github.com/" + Repo + "/releases/tag/" + tag, "", nil
	}}
}

type memFS struct {
	files  map[string][]byte
	writes int
}

func newMemFS() *memFS { return &memFS{files: map[string][]byte{}} }

func (m *memFS) ReadFile(p string) ([]byte, error) {
	b, ok := m.files[p]
	if !ok {
		return nil, os.ErrNotExist
	}
	return b, nil
}

func (m *memFS) WriteFile(p string, b []byte) error {
	m.writes++
	m.files[p] = append([]byte(nil), b...)
	return nil
}

const cachePath = "/home/u/.cache/hive/latest.json"

func checker(h Doer, fs CacheFS, clk *fakeClock) *Checker {
	return &Checker{HTTP: h, FS: fs, Now: clk.Now, CachePath: cachePath, URL: LatestURL, Timeout: time.Second}
}

// --- versions ----------------------------------------------------------------

func TestParseAcceptsOnlyReleaseVersions(t *testing.T) {
	for _, v := range []string{"v0.5.0", "0.5.0", "v10.20.30"} {
		if !Comparable(v) {
			t.Errorf("%q should be comparable", v)
		}
	}
	for _, v := range []string{"dev", "", "v0.5", "v0.5.0-rc1", "v0.5.0+dirty",
		"v0.5.1-0.20261216120000-abcdef123456", "v0.5.1-0.20261216120000-abcdef123456+dirty", "v01.2.3", "(devel)"} {
		if Comparable(v) {
			t.Errorf("%q must not be comparable", v)
		}
	}
}

func TestBehind(t *testing.T) {
	cases := []struct {
		cur, latest string
		want        bool
	}{
		{"v0.5.0", "v0.6.0", true},
		{"v0.5.0", "v0.5.1", true},
		{"v0.9.0", "v0.10.0", true},
		{"v0.6.0", "v0.6.0", false},
		{"v0.7.0", "v0.6.0", false},
		{"dev", "v0.6.0", false},
		{"v0.5.1-0.20261216120000-abcdef123456", "v0.6.0", false},
		{"v0.5.0", "garbage", false},
	}
	for _, c := range cases {
		if got := Behind(c.cur, c.latest); got != c.want {
			t.Errorf("Behind(%q, %q) = %v, want %v", c.cur, c.latest, got, c.want)
		}
	}
}

func TestTagFromLocation(t *testing.T) {
	if tag, err := TagFromLocation("https://github.com/hive-agi/hive-mcp-cli/releases/tag/v0.6.0"); err != nil || tag != "v0.6.0" {
		t.Errorf("got %q %v", tag, err)
	}
	if tag, err := TagFromLocation("/hive-agi/hive-mcp-cli/releases/tag/0.6.1"); err != nil || tag != "v0.6.1" {
		t.Errorf("a tag without v is normalised: %q %v", tag, err)
	}
	for _, loc := range []string{"", "https://github.com/login", "https://x/releases/tag/nightly"} {
		if _, err := TagFromLocation(loc); err == nil {
			t.Errorf("%q should be refused", loc)
		}
	}
}

// --- checker and its cache ---------------------------------------------------

func TestLatestFetchesOnceThenUsesTheCacheFor24h(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	h, fs := redirectTo("v0.6.0"), newMemFS()
	c := checker(h, fs, clk)

	if tag, ok := c.Latest(context.Background()); !ok || tag != "v0.6.0" {
		t.Fatalf("first check: %q %v", tag, ok)
	}
	if _, ok := fs.files[cachePath]; !ok {
		t.Fatal("the answer was not cached")
	}
	clk.Advance(23 * time.Hour)
	if tag, ok := c.Latest(context.Background()); !ok || tag != "v0.6.0" || h.calls != 1 {
		t.Fatalf("within 24h the cache answers: %q %v calls=%d", tag, ok, h.calls)
	}
	clk.Advance(2 * time.Hour)
	c.Latest(context.Background())
	if h.calls != 2 {
		t.Fatalf("after 24h the redirect is asked again, calls=%d", h.calls)
	}
}

func TestLatestFailureSaysNothingAndBacksOffAnHour(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	h := &fakeHTTP{answer: func(string) (int, string, string, error) { return 0, "", "", errors.New("offline") }}
	c := checker(h, newMemFS(), clk)

	if tag, ok := c.Latest(context.Background()); ok || tag != "" {
		t.Fatalf("a failed check answers nothing, got %q %v", tag, ok)
	}
	clk.Advance(30 * time.Minute)
	c.Latest(context.Background())
	if h.calls != 1 {
		t.Fatalf("a recent failure is not retried, calls=%d", h.calls)
	}
	clk.Advance(31 * time.Minute)
	c.Latest(context.Background())
	if h.calls != 2 {
		t.Fatalf("after an hour it retries, calls=%d", h.calls)
	}
}

func TestLatestRefusesANonRedirectAnswer(t *testing.T) {
	clk := &fakeClock{t: time.Now()}
	h := &fakeHTTP{answer: func(string) (int, string, string, error) { return 200, "", "<html>", nil }}
	if _, ok := checker(h, newMemFS(), clk).Latest(context.Background()); ok {
		t.Fatal("a 200 page is not a release")
	}
}

func TestLatestIgnoresACorruptOrFutureCache(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	for name, content := range map[string]string{
		"corrupt":   "{not json",
		"bad tag":   `{"latest":"dev","checked_at":"2026-12-16T11:00:00Z"}`,
		"from 2030": `{"latest":"v9.9.9","checked_at":"2030-01-01T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			fs := newMemFS()
			fs.files[cachePath] = []byte(content)
			h := redirectTo("v0.6.0")
			tag, ok := checker(h, fs, clk).Latest(context.Background())
			if !ok || tag != "v0.6.0" || h.calls != 1 {
				t.Fatalf("got %q %v calls=%d", tag, ok, h.calls)
			}
		})
	}
}

func TestLatestTimesOut(t *testing.T) {
	clk := &fakeClock{t: time.Now()}
	c := checker(nil, newMemFS(), clk)
	c.Timeout = 20 * time.Millisecond
	c.HTTP = doerFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	start := time.Now()
	if _, ok := c.Latest(context.Background()); ok {
		t.Fatal("a timed-out check answers nothing")
	}
	if time.Since(start) > time.Second {
		t.Fatal("the timeout was not honoured")
	}
}

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

// --- notice silences ---------------------------------------------------------

func env(vars map[string]string, tty, mcp bool) Env {
	return Env{Getenv: func(k string) string { return vars[k] }, StderrTTY: tty, MCP: mcp}
}

func TestSilenced(t *testing.T) {
	human := env(nil, true, false)
	if r := Silenced(human, []string{"detect"}); r != "" {
		t.Fatalf("a human at a terminal hears the notice, silenced by %q", r)
	}
	cases := map[string]struct {
		e    Env
		args []string
	}{
		"mcp":           {env(nil, true, true), nil},
		"not a tty":     {env(nil, false, false), nil},
		"CI":            {env(map[string]string{"CI": "true"}, true, false), nil},
		"opt out":       {env(map[string]string{NoCheckEnv: "1"}, true, false), nil},
		"completion":    {env(map[string]string{"COMP_LINE": "hive de"}, true, false), nil},
		"update --self": {human, []string{"update", "--self"}},
		"upgrade -s":    {human, []string{"upgrade", "--dry-run", "-s"}},
	}
	for name, c := range cases {
		if Silenced(c.e, c.args) == "" {
			t.Errorf("%s: the notice must be silenced", name)
		}
	}
	if Silenced(env(map[string]string{NoCheckEnv: "0"}, true, false), nil) != "" {
		t.Error("HIVE_NO_UPDATE_CHECK=0 does not opt out")
	}
}

func TestNoticeLine(t *testing.T) {
	if got, want := Notice("v0.5.0", "v0.6.0"), "hive v0.5.0 is behind v0.6.0: hive update --self"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if Notice("v0.6.0", "v0.6.0") != "" || Notice("dev", "v0.6.0") != "" {
		t.Error("only an older release gets a line")
	}
}

type fixedLatest struct {
	tag   string
	ok    bool
	calls int
}

func (f *fixedLatest) Latest(context.Context) (string, bool) { f.calls++; return f.tag, f.ok }

func TestStartNeverAsksForADevBuildOrASilencedRun(t *testing.T) {
	l := &fixedLatest{tag: "v0.6.0", ok: true}
	if Start(context.Background(), l, "dev", env(nil, true, false), nil)() != "" ||
		Start(context.Background(), l, "v0.5.0", env(nil, true, true), nil)() != "" {
		t.Fatal("no line")
	}
	if l.calls != 0 {
		t.Fatalf("a silenced or dev run must not even check, calls=%d", l.calls)
	}
	if got := Start(context.Background(), l, "v0.5.0", env(nil, true, false), nil)(); !strings.Contains(got, "behind v0.6.0") {
		t.Fatalf("got %q", got)
	}
}
