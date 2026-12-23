package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hive-agi/hive-mcp-cli/internal/auth/domain"
)

func TestMCPLoginAsksForItsScopeAndLeavesTheAccountAlone(t *testing.T) {
	w := newWorld(pro, domain.Environment{OverSSH: true})
	res, err := MCPLogin(context.Background(), w.Deps, "")
	if err != nil || res.CredentialsStore != "memory" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if got := w.idp.sawScopes[0].String(); got != "openid offline_access hive:mcp" {
		t.Errorf("asked for %q", got)
	}
	if w.sessions.s != nil || w.accounts.minted != 0 || w.maven.holds != "" {
		t.Error("an MCP sign-in must not sign in to the store")
	}
	if tok, err := MCPAccessToken(context.Background(), w.Deps); err != nil || tok != "access-device" {
		t.Errorf("tok=%q err=%v", tok, err)
	}
}

// A realm without the scope refuses the whole request, so the account login
// must keep working there.
func TestLoginDoesNotAskForTheMCPScope(t *testing.T) {
	w := newWorld(pro, domain.Environment{OverSSH: true})
	if _, err := Login(context.Background(), w.Deps, ""); err != nil {
		t.Fatal(err)
	}
	for _, s := range w.idp.sawScopes {
		if strings.Contains(s.String(), "mcp") {
			t.Errorf("hive login asked for %q", s)
		}
	}
}

func TestTheTwoSignInsKeepTheirOwnTokens(t *testing.T) {
	w := newWorld(pro, desktop)
	Login(context.Background(), w.Deps, "")
	MCPLogin(context.Background(), w.Deps, domain.MethodDevice)
	account, _ := AccessToken(context.Background(), w.Deps)
	mcp, _ := MCPAccessToken(context.Background(), w.Deps)
	if account != "access-browser" || mcp != "access-device" {
		t.Errorf("account=%q mcp=%q", account, mcp)
	}
}

func TestMCPAccessTokenRefreshesWhenExpired(t *testing.T) {
	w := newWorld(pro, desktop)
	MCPLogin(context.Background(), w.Deps, "")
	w.Clock.(*fakeClock).now = fixedNow.Add(2 * time.Hour)
	tok, err := MCPAccessToken(context.Background(), w.Deps)
	if err != nil || tok != "access-refreshed" || w.idp.refreshCalls != 1 {
		t.Fatalf("tok=%q err=%v refreshes=%d", tok, err, w.idp.refreshCalls)
	}
	if stored, _ := tokensAt(w.creds, keyMCP); stored.Refresh == "" {
		t.Error("a non-rotating issuer's refresh token must be kept")
	}
}

func TestMCPAccessTokenSaysWhatToRun(t *testing.T) {
	w := newWorld(pro, desktop)
	_, err := MCPAccessToken(context.Background(), w.Deps)
	if err == nil || !strings.Contains(err.Error(), "hive auth mcp-login") {
		t.Errorf("err=%v", err)
	}
}

func TestLogoutEndsTheMCPSignInToo(t *testing.T) {
	w := newWorld(pro, desktop)
	MCPLogin(context.Background(), w.Deps, "")
	res, err := Logout(context.Background(), w.Deps)
	if !errors.Is(err, domain.ErrNotSignedIn) || !res.MCPEnded || w.idp.revoked != "refresh-browser" || len(w.creds) != 0 {
		t.Errorf("res=%+v err=%v revoked=%q left=%v", res, err, w.idp.revoked, w.creds)
	}
}
