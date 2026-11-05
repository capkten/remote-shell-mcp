package mcptools

import (
	"context"
	"encoding/json"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"time"
)

func RegisterControl(srv *server.MCPServer, st *State) {
	for _, op := range []string{"list", "connect", "disconnect", "containers", "open", "run", "read", "write", "resize", "close"} {
		op := op
		options := []mcp.ToolOption{}
		if op == "open" || op == "run" {
			options = append(options, mcp.WithString("target_id", mcp.Description("Saved SSH target ID; automatically connect, no workspace required. Mutually exclusive with id.")), mcp.WithString("cwd", mcp.Description("Optional remote absolute directory; omitted uses remote default directory.")), mcp.WithString("container", mcp.Description("Optional Docker container on the SSH host.")), mcp.WithString("shell", mcp.Description("/bin/sh (default) or /bin/bash.")))
		}
		if op == "connect" {
			options = append(options, mcp.WithString("password", mcp.Description("Ephemeral SSH password. Prefer entering in the desktop connection dialog; never store in workspace metadata.")))
		}
		options = append(options, mcp.WithDescription("Managed remote workspace operation: "+op+". Use list to find configured workspace IDs. open/run id is workspace ID; read/write/resize/close id is run ID. open creates persistent PTY; run creates a tracked job. owner is required for open/run and must match for write/resize/close; it prevents accidental cross-writes, not an authorization boundary. No local fallback. Shell state is not restored after daemon restart; logs remain."), mcp.WithString("id"), mcp.WithString("owner"), mcp.WithString("title"), mcp.WithString("command"), mcp.WithString("data"), mcp.WithNumber("cursor"), mcp.WithNumber("rows"), mcp.WithNumber("cols"))
		srv.AddTool(mcp.NewTool("workspace_"+op, options...), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			b, e := json.Marshal(r.GetArguments())
			if e != nil {
				return resultErr(e)
			}
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			v, e := st.Control.Call(ctx, op, b)
			if e != nil {
				return resultErr(e)
			}
			return st.resultJSON(v)
		})
	}
}
