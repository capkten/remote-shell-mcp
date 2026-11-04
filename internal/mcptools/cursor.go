package mcptools

import (
	"context"
	"errors"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerCursor(srv *server.MCPServer, st *State) {
	srv.AddTool(mcp.NewTool("ssh_shell_read_cursor", mcp.WithDescription("Read retained shell output without consuming other readers. Memory bounded; truncated=true means older bytes were dropped."), mcp.WithString("session_id", mcp.Required()), mcp.WithString("shell_id", mcp.Required()), mcp.WithNumber("cursor")), func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		sid, e := r.RequireString("session_id")
		if e != nil {
			return resultErr(e)
		}
		id, e := r.RequireString("shell_id")
		if e != nil {
			return resultErr(e)
		}
		s, e := st.SSH.Get(sid)
		if e != nil {
			return resultErr(e)
		}
		sh, e := s.GetShell(id)
		if e != nil {
			return resultErr(e)
		}
		c := r.GetInt("cursor", 0)
		if c < 0 {
			return resultErr(errors.New("cursor must be nonnegative"))
		}
		return st.resultJSON(sh.ReadCursor(int64(c)))
	})
}
