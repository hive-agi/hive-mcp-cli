package pipeline

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hive-agi/hive-mcp-cli/internal/auth/domain"
	"github.com/hive-agi/hive-mcp-cli/internal/auth/policy"
)

// keyMCP holds the tokens of a remote hive's MCP endpoint, apart from the
// account's own. Login must not ask for their scope: a realm that does not
// know a scope refuses the whole sign-in, and most accounts have no server.
const keyMCP = "mcp-token"

// MCPLoginResult is what a completed MCP sign-in tells the boundary to report.
type MCPLoginResult struct {
	SessionOnly      bool // the account could not hold an offline session
	CredentialsStore string
}

// MCPLogin signs in for a remote hive's MCP endpoint with method (empty:
// policy chooses). It touches neither the account session nor the store.
func MCPLogin(ctx context.Context, d Deps, method domain.Method) (MCPLoginResult, error) {
	var res MCPLoginResult
	tok, sessionOnly, err := signIn(ctx, d, method, policy.MCPScopes())
	if err != nil {
		return res, err
	}
	if err := policy.CheckGranted(tok, domain.ScopeMCP); err != nil {
		return res, err
	}
	b, err := json.Marshal(tok)
	if err != nil {
		return res, err
	}
	// The replaced token is not revoked: Keycloak ends the client's whole
	// session, which a second sign-in from the same browser shares.
	if err := d.Credentials.Set(keyMCP, string(b)); err != nil {
		return res, err
	}
	res.SessionOnly, res.CredentialsStore = sessionOnly, d.Credentials.Kind()
	return res, nil
}

// MCPAccessToken is a currently valid access token for a remote hive's MCP
// endpoint, renewed from the stored refresh token when it has expired.
func MCPAccessToken(ctx context.Context, d Deps) (string, error) {
	t, err := renewed(ctx, d, keyMCP, "hive auth mcp-login")
	if errors.Is(err, domain.ErrNotFound) {
		return "", errors.New("no MCP sign-in on this machine: run hive auth mcp-login")
	}
	return t, err
}

// endMCP ends the MCP sign-in, if there is one, and reports whether there was.
func endMCP(ctx context.Context, d Deps) bool {
	tok, err := tokensAt(d.Credentials, keyMCP)
	if errors.Is(err, domain.ErrNotFound) {
		return false
	}
	if err == nil && tok.Refresh != "" {
		_ = d.IdP.Revoke(ctx, tok.Refresh)
	}
	return d.Credentials.Delete(keyMCP) == nil
}
