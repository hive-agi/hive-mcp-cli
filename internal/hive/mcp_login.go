package hive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/BuddhiLW/bonzai"
	"github.com/fatih/color"
	"github.com/hive-agi/hive-mcp-cli/internal/auth/domain"
	"github.com/hive-agi/hive-mcp-cli/internal/auth/pipeline"
	"github.com/hive-agi/hive-mcp-cli/internal/auth/policy"
)

var authMCPLoginCmd = &bonzai.Cmd{
	Name:  "mcp-login",
	Short: "sign in for a remote hive's MCP endpoint",

	Long: `Sign in for the MCP endpoint of a hive that runs somewhere else.

  hive auth mcp-login            open the browser, sign in, come back here
  hive auth mcp-login --device   print a one-time code to approve on any device

Asks the sign-in server for a token that a remote hive accepts (scope hive:mcp)
and keeps it apart from the account session of hive login: neither needs the
other. A remote hive also checks your role, so a sign-in that works here can
still be refused there. hive logout ends both.`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		var method domain.Method
		for _, a := range args {
			switch a {
			case "--device", "-d", "--no-browser":
				method = domain.MethodDevice
			case "--web", "-w":
				method = domain.MethodBrowser
			default:
				return fmt.Errorf("unknown option %q; see hive help auth mcp-login", a)
			}
		}
		d, err := authDeps()
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		res, err := pipeline.MCPLogin(ctx, d, method)
		if policy.Classify(err) == domain.FailureUnknownScope {
			return errors.New("the sign-in server does not offer the hive:mcp scope to this CLI")
		}
		if err != nil {
			return signInError(err)
		}
		fmt.Println(color.GreenString("✓"), "Signed in for remote MCP; token stored in", res.CredentialsStore)
		return nil
	},
}

var authMCPTokenCmd = &bonzai.Cmd{
	Name:  "mcp-token",
	Short: "print a current remote MCP access token",
	Do: func(x *bonzai.Cmd, args ...string) error {
		d, err := authDeps()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		t, err := pipeline.MCPAccessToken(ctx, d)
		if err != nil {
			return err
		}
		fmt.Println(t)
		return nil
	},
}
