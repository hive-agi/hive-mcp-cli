// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package main

import (
	"log"

	bmcp "github.com/BuddhiLW/bonzai/mcp"
	"github.com/hive-agi/hive-mcp-cli/internal/hive"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
	"github.com/mark3labs/mcp-go/server"
)

func main() {
	// Create MCP server from Bonzai command tree
	// OnlyTagged() ensures only commands with Mcp metadata are exposed.
	// WithVersion: without it the server reports bonzai's default "1.0.0" in
	// its initialize answer, whatever release this binary is.
	s := bmcp.NewServer(hive.Cmd, bmcp.OnlyTagged(), bmcp.WithVersion(version.String()))

	// Start the server with stdio transport
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
