// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

// Package selfupdate answers two questions about the hive binary itself:
// which release is the latest (Checker), and how to replace this binary with
// it without trusting anything install.sh would not (Updater).
//
// Strata, CPPB style:
//
//	collect  Checker.Latest     reads the cache, else the releases/latest redirect
//	promote  Parse, Behind      pure: is this build an older release?
//	         Silenced, Notice   pure: may a line be printed, and which one
//	boundary Updater.Run        downloads, verifies and swaps the binary
//
// Every effect goes through a port (Clock, Doer, CacheFS), so the tests run
// with a fake clock, a fake HTTP port and an in-memory cache.
package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Repo is the GitHub repository the hive binaries are released from.
	Repo = "hive-agi/hive-mcp-cli"
	// LatestURL redirects to the newest release's tag page. It is what
	// install.sh's latest_version reads: the redirect carries the tag, and
	// unlike the API it is not rate-limited for unauthenticated callers.
	LatestURL = "https://github.com/" + Repo + "/releases/latest"
	// CheckTimeout bounds the one request a check makes. A check that cannot
	// answer in time says nothing.
	CheckTimeout = 2 * time.Second
	// CacheTTL is how long a known latest version is believed.
	CacheTTL = 24 * time.Hour
	// FailureTTL is how long a failed check is remembered, so an offline
	// machine does not pay the timeout on every command.
	FailureTTL = time.Hour
)

// --- ports -------------------------------------------------------------------

// Clock is the time source.
type Clock func() time.Time

// Doer sends one HTTP request; *http.Client is one.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// CacheFS is the filesystem the cache lives on.
type CacheFS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}

// OSCacheFS is the real filesystem. WriteFile replaces the file atomically,
// so two hive processes never read half a cache.
type OSCacheFS struct{}

// ReadFile reads path.
func (OSCacheFS) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// WriteFile writes data to path through a temporary file and a rename.
func (OSCacheFS) WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".latest-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// NoRedirectClient answers the redirect itself instead of following it: the
// tag is in the Location header, and the page behind it is never needed.
func NoRedirectClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// DefaultCachePath is <user cache dir>/hive/latest.json: ~/.cache/hive on
// Linux (honouring XDG_CACHE_HOME), ~/Library/Caches/hive on macOS.
func DefaultCachePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "hive", "latest.json")
}

// --- cache -------------------------------------------------------------------

// CacheEntry is what latest.json holds. Latest is empty when the last check
// failed; the entry then only stops a retry until FailureTTL has passed.
type CacheEntry struct {
	Latest    string    `json:"latest,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

// Fresh reports whether the entry may be used at now. A checked_at in the
// future (a clock that jumped back) is never fresh.
func (e CacheEntry) Fresh(now time.Time) bool {
	if e.CheckedAt.IsZero() || e.CheckedAt.After(now) {
		return false
	}
	ttl := CacheTTL
	if e.Latest == "" {
		ttl = FailureTTL
	}
	return now.Sub(e.CheckedAt) < ttl
}

// --- checker -----------------------------------------------------------------

// Checker finds the latest release, through the cache when it is fresh.
type Checker struct {
	HTTP      Doer
	FS        CacheFS
	Now       Clock
	CachePath string
	URL       string
	Timeout   time.Duration
}

// NewChecker wires a Checker to the machine.
func NewChecker() *Checker {
	return &Checker{
		HTTP:      NoRedirectClient(CheckTimeout),
		FS:        OSCacheFS{},
		Now:       time.Now,
		CachePath: DefaultCachePath(),
		URL:       LatestURL,
		Timeout:   CheckTimeout,
	}
}

// Latest is the latest release tag (v0.6.0) and true, or "" and false when it
// is not known: offline, a timeout, a malformed answer, a recent failure. It
// never returns an error, because a failed check must say nothing.
func (c *Checker) Latest(ctx context.Context) (string, bool) {
	if e, ok := c.readCache(); ok && e.Fresh(c.Now()) {
		return e.Latest, e.Latest != ""
	}
	tag, err := c.Fetch(ctx)
	entry := CacheEntry{Latest: tag, CheckedAt: c.Now()}
	if err != nil {
		entry = CacheEntry{CheckedAt: c.Now(), Error: err.Error()}
	}
	c.writeCache(entry)
	return tag, err == nil
}

// Cached is the latest tag from the cache alone, with no request.
func (c *Checker) Cached() (string, bool) {
	e, ok := c.readCache()
	if !ok || !e.Fresh(c.Now()) || e.Latest == "" {
		return "", false
	}
	return e.Latest, true
}

// Fetch asks the redirect, ignoring the cache.
func (c *Checker) Fetch(ctx context.Context) (string, error) {
	if c.HTTP == nil {
		return "", errors.New("no HTTP client")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = CheckTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	url := c.URL
	if url == "" {
		url = LatestURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("%s answered %d, not a redirect", url, resp.StatusCode)
	}
	return TagFromLocation(resp.Header.Get("Location"))
}

// TagFromLocation extracts the tag from a releases/tag/<tag> URL and accepts
// it only when it is a release version.
func TagFromLocation(loc string) (string, error) {
	const marker = "/releases/tag/"
	i := strings.LastIndex(loc, marker)
	if i < 0 {
		return "", fmt.Errorf("redirect %q names no release tag", loc)
	}
	tag := loc[i+len(marker):]
	if j := strings.IndexAny(tag, "?#/"); j >= 0 {
		tag = tag[:j]
	}
	if !Comparable(tag) {
		return "", fmt.Errorf("latest tag %q is not a release version", tag)
	}
	return Tag(tag), nil
}

func (c *Checker) readCache() (CacheEntry, bool) {
	var e CacheEntry
	if c.FS == nil || c.CachePath == "" {
		return e, false
	}
	b, err := c.FS.ReadFile(c.CachePath)
	if err != nil {
		return e, false
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return CacheEntry{}, false
	}
	if e.Latest != "" && !Comparable(e.Latest) {
		return CacheEntry{}, false
	}
	return e, true
}

func (c *Checker) writeCache(e CacheEntry) {
	if c.FS == nil || c.CachePath == "" {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	_ = c.FS.WriteFile(c.CachePath, b) // a cache that cannot be written only costs a request
}
