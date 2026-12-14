package mcpclient

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ys-ll/uniterm/backend/store"
)

// stdioServerEnv makes the test binary act as a stdio MCP server, so the
// real defaultDial (subprocess + CommandTransport) can be exercised without
// external tools.
const stdioServerEnv = "MCPCLIENT_TEST_STDIO_SERVER"

func TestMain(m *testing.M) {
	if os.Getenv(stdioServerEnv) == "1" {
		server := mcp.NewServer(&mcp.Implementation{Name: "stdio-test-server", Version: "1.0.0"}, nil)
		server.AddTool(&mcp.Tool{Name: "ping", Description: "reply pong", InputSchema: map[string]any{"type": "object"}},
			func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "pong"}}}, nil
			})
		_ = server.Run(context.Background(), &mcp.StdioTransport{})
		return
	}
	os.Exit(m.Run())
}

// A stdio server must outlive the connect call: the subprocess was tied to
// ensureConn's 20 s connect context, which is cancelled as soon as the
// connection is established, so every later tool call hit EOF.
func TestStdioServerStaysUpAfterConnect(t *testing.T) {
	ctx := context.Background()
	m := NewManager(store.NewMCPClientStore(t.TempDir()))
	defer m.CloseAll()
	m.ensureConn(ctx, store.MCPClientConfig{
		Name: "stdio", Transport: store.MCPTransportStdio, Enabled: true,
		Command: os.Args[0], Env: map[string]string{stdioServerEnv: "1"},
	})
	if tools := m.ListTools(); len(tools) != 1 || tools[0].QualifiedName != "mcp__stdio__ping" {
		t.Fatalf("tools = %+v (statuses %+v)", tools, m.Statuses(nil))
	}
	time.Sleep(200 * time.Millisecond) // let a killed subprocess actually exit
	for i := 0; i < 2; i++ {
		callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, err := m.CallTool(callCtx, "mcp__stdio__ping", map[string]any{})
		cancel()
		if err != nil || out != "pong" {
			t.Fatalf("call %d = %q, %v", i+1, out, err)
		}
	}
}
