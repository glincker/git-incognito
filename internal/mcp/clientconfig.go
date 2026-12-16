package mcp

import "fmt"

const serverName = "git-incognito"

// ClientConfig returns a paste ready config object for an MCP client.
func ClientConfig(client string, args []string) (map[string]any, error) {
	entry := map[string]any{"command": "git-incognito", "args": args}
	switch client {
	case "claude":
		entry["type"] = "stdio"
		return map[string]any{"mcpServers": map[string]any{serverName: entry}}, nil
	case "cursor":
		return map[string]any{"mcpServers": map[string]any{serverName: entry}}, nil
	case "generic":
		return map[string]any{"name": serverName, "transport": "stdio", "command": "git-incognito", "args": args}, nil
	}
	return nil, fmt.Errorf("unknown client %q, use claude, cursor or generic", client)
}
