# xk6-mcp

A k6 extension for testing [Model Context Protocol (MCP)](https://modelcontextprotocol.io/introduction) servers.

> [!CAUTION]
> This extension is **experimental** and not officially supported by Grafana Labs.

## Installation

Building this extension requires Go 1.27.4 or later and k6 v2. It has been verified with k6 v2.4.0.
The extension negotiates MCP protocol 2025-11-25 to preserve support for `ping`.

1. First, ensure you have [xk6](https://github.com/grafana/xk6) installed:
```bash
go install go.k6.io/xk6/cmd/xk6@latest
```

2. Build a k6 binary with the xk6-mcp extension:
```bash
xk6 build v2.4.0 --with github.com/dgzlopes/xk6-mcp \
  --replace github.com/gorilla/websocket=github.com/gorilla/websocket@v1.5.4-0.20240701034025-d67f41855da4 \
  --replace golang.org/x/crypto=golang.org/x/crypto@v0.60.0
```

The temporary overrides fix vulnerabilities in k6 dependencies until a k6 release includes fixes.

3. Import the mcp module in your script, at the top of your test script:
```javascript
import mcp from 'k6/x/mcp';
```

4. The built binary will be in your current directory. You can move it to your PATH or use it directly:
```bash
./k6 run script.js
```

## Example

> ⚠️ This example depends on [mcp-example-server](https://github.com/dgzlopes/mcp-example-server)   
> You can download the latest version from the releases page.

```javascript
import mcp from 'k6/x/mcp';

export default function () {
  // Initialize MCP Client with stdio transport
  const client = new mcp.StdioClient({
    path: './mcp-example-server',
  });

  // Check connection to MCP server
  console.log('MCP server running:', client.ping());

  // List all available tools
  console.log('Tools available:');
  const tools = client.listAllTools().tools;
  tools.forEach(tool => console.log(`  - ${tool.name}`));

  // List all available resources
  console.log('Resources available:');
  const resources = client.listAllResources().resources;
  resources.forEach(resource => console.log(`  - ${resource.uri}`));

  // List all available prompts
  console.log('Prompts available:');
  const prompts = client.listAllPrompts().prompts;
  prompts.forEach(prompt => console.log(`  - ${prompt.name}`));

  // Call a sample tool
  const toolResult = client.callTool({ name: 'greet', arguments: { name: 'Grafana k6' } });
  console.log(`Greet tool response: "${toolResult.content[0].text}"`);

  // Read a sample resource
  const resourceContent = client.readResource({ uri: 'embedded:info' });
  console.log(`Resource content: ${resourceContent.contents[0].text}`);

  // Get a sample prompt
  const prompt = client.getPrompt({ name: 'greet' });
  console.log(`Prompt: ${prompt.messages[0].content.text}`);
}
```

### F.A.Q.

### What about non-stdio transports?

Both SSE and Streamable HTTP are supported too! 

You can use them like this:

```javascript
// SSE
const client = new mcp.SSEClient({
    base_url: 'http://localhost:3002',
});

// Streamable HTTP
const client = new mcp.StreamableHTTPClient({
    base_url: 'http://localhost:3001',
});
```

#### What about pagination?

The extension offers two ways to list resources, tools, and prompts:

```javascript
// With All: Handles pagination automatically
const allTools = client.listAllTools();
const allResources = client.listAllResources();
const allPrompts = client.listAllPrompts();

// Without All: Requires manual pagination
const first = client.listTools()
const second = client.listTools({ cursor: first.next_cursor });
```

#### What about metrics?

The extension automatically tracks RED-style metrics for every MCP operation:

- `mcp_request_duration` (trend): Duration of each MCP request (in milliseconds).
- `mcp_request_count` (counter): Number of MCP requests made.
- `mcp_request_errors` (counter): Number of failed MCP requests.

Each metric is tagged wit:
- `method`: The MCP method called (e.g., `GetPrompt`, `ListTools`).
