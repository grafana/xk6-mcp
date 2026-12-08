package compare

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/grafana/sobek"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
	"go.k6.io/k6/v2/js/common"
	"go.k6.io/k6/v2/js/modulestest"
	"go.k6.io/k6/v2/lib"
	"go.k6.io/k6/v2/metrics"
)

func testServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "greet"}, func(_ context.Context, _ *mcp.CallToolRequest, args struct {
		Name string `json:"name"`
	}) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Hello " + args.Name}}}, nil, nil
	})
	return server
}

func TestMCPServer(t *testing.T) {
	if os.Getenv("MCP_TEST_SERVER") != "1" {
		return
	}
	if err := testServer().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestClients(t *testing.T) {
	server := testServer()
	emptyServer := mcp.NewServer(&mcp.Implementation{Name: "empty", Version: "1"}, nil)
	for _, tc := range []struct {
		name    string
		handler http.Handler
		empty   bool
	}{
		{"SSEClient", mcp.NewSSEHandler(func(*http.Request) *mcp.Server { return server }, nil), false},
		{"StreamableHTTPClient", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil), false},
		{"StreamableHTTPClient", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return emptyServer }, nil), true},
		{"StdioClient", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			registry := metrics.NewRegistry()
			rt := sobek.New()
			rt.SetFieldNameMapper(common.FieldNameMapper{})
			vu := &modulestest.VU{CtxField: ctx, RuntimeField: rt, InitEnvField: &common.InitEnvironment{TestPreInitState: &lib.TestPreInitState{Registry: registry, Logger: logrus.New()}}}
			instance := (&MCP{}).NewModuleInstance(vu)
			vu.InitEnvField = nil
			vu.StateField = &lib.State{Dialer: &net.Dialer{}, Samples: make(chan metrics.SampleContainer, 100), Tags: lib.NewVUStateTags(registry.RootTagSet())}
			for name, constructor := range instance.Exports().Named {
				if err := rt.Set(name, constructor); err != nil {
					t.Fatal(err)
				}
			}
			config := fmt.Sprintf(`{path: %q, args: ["-test.run=^TestMCPServer$"], env: {MCP_TEST_SERVER: "1"}}`, os.Args[0])
			if tc.handler != nil {
				httpServer := httptest.NewServer(tc.handler)
				t.Cleanup(httpServer.Close)
				config = fmt.Sprintf(`{base_url: %q}`, httpServer.URL)
			}
			_, err := rt.RunString(fmt.Sprintf(`var client = new %s(%s);
     if (!client.ping()) throw new Error("ping failed");
     let tools = client.listAllTools({}).tools;
     if (%t) {
       for (const list of [tools, client.listAllResources({}).resources, client.listAllPrompts({}).prompts]) {
         if (!Array.isArray(list) || list.length !== 0) throw new Error("empty list must be an array");
       }
     } else {
       if (tools.length !== 1 || tools[0].name !== "greet") throw new Error("list failed");
       let result = client.callTool({name: "greet", arguments: {name: "k6"}});
       if (result.content[0].text !== "Hello k6") throw new Error("call failed");
     }`, tc.name, config, tc.empty))
			if err != nil {
				t.Fatal(err)
			}
			var client *Client
			if err := rt.ExportTo(rt.Get("client"), &client); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.session.Close() }()
			if client.metrics.RequestDuration != registry.Get("mcp_request_duration") ||
				client.metrics.RequestCount != registry.Get("mcp_request_count") ||
				client.metrics.RequestErrors != registry.Get("mcp_request_errors") {
				t.Fatal("client metrics belong to a different registry")
			}
			cancel()
			done := make(chan struct{})
			go func() {
				_ = client.session.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("session did not close after VU cancellation")
			}
		})
	}
}
