# AI clients and MCP

FastInvoice can answer questions from an AI client and prepare drafts for you through the [Model Context Protocol](https://modelcontextprotocol.io). This is optional and **turned off** in a new workspace.

The client starts `fastinvoice mcp` on your computer and talks to it over standard input and output. FastInvoice opens no network port for this. The web interface does not have to be running, but you need it to change permissions and approve changes.

> The AI client receives the records it asks for and may send them to its provider. Check the terms of that provider before you turn on access.

## Turn it on

Open **AI & MCP** and choose:

| Permission | Default | Effect |
| --- | --- | --- |
| Enable MCP access | Off | Without it every tool call is refused |
| Allow read-only tools | On | Look up records and reports |
| Allow write tools | Off | Prepare clients, catalog items and drafts |
| Require confirmation for write operations | On | Changes wait on the AI & MCP page until you approve them |

FastInvoice checks these on every call, so a change applies at once to clients that are already connected. The page also lists recent calls.

## Connect a client

The **AI & MCP** page shows the exact text for your computer. The examples below use `/path/to/fastinvoice`; use the full path of your program. On Windows, write backslashes twice in JSON: `C:\\Tools\\fastinvoice.exe`.

If you use another data folder, add `"--data-dir", "/path/to/folder"` after `"mcp"`.

### Claude Desktop

Open **Settings → Developer → Edit Config** and add the server. Keep other servers that are listed.

```json
{
  "mcpServers": {
    "fastinvoice": {
      "command": "/path/to/fastinvoice",
      "args": ["mcp"]
    }
  }
}
```

Quit Claude Desktop completely and start it again. See the [official guide](https://modelcontextprotocol.io/docs/develop/connect-local-servers).

### Claude Code

```sh
claude mcp add --transport stdio fastinvoice -- /path/to/fastinvoice mcp
```

This adds it for the current project. Put `--scope user` before the name to use it in all projects. Check it with `claude mcp list`. See the [official guide](https://code.claude.com/docs/en/mcp).

### ChatGPT Desktop

1. In FastInvoice, open **AI & MCP**, select **ChatGPT Desktop**, and download the plugin ZIP.
2. If the option is available for your ChatGPT account, open **Plugins** in ChatGPT on the web and choose **Add ZIP file**. Select the downloaded ZIP.
3. Open ChatGPT Desktop and start a new conversation with the FastInvoice plugin. Enable the desired permissions in FastInvoice under **AI & MCP**.

The ZIP is generated for this installation, including its executable path and any non-default data folder. It does not contain FastInvoice or your records. Regenerate and re-import it if those paths change; avoid sharing it because it contains local paths. The local server requires ChatGPT Desktop on the same computer. ZIP import depends on account and workspace availability. See [OpenAI's plugin guide](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt).

### What has been tested

The server was tested as a real process with the official Go MCP SDK client and with a plain JSON-RPC client. The generated plugin was installed in an isolated Codex marketplace and its macOS launcher was tested against a real MCP process. Import in ChatGPT Desktop and execution on Windows have not yet been verified end to end. The other settings have not been tested in Claude Desktop or Claude Code with this version.

## Tools

Read tools: `get_business_profile`, `list_clients`, `search_clients`, `get_client`, `get_client_history`, `list_invoices`, `get_invoice`, `get_overdue_invoices`, `get_outstanding_balance`, `list_quotes`, `list_products`, `list_payments`, `list_expenses`, `get_revenue_report`, `get_sales_report`, `get_expense_report`, `get_tax_summary`, `get_dashboard_summary`.

Write tools: `create_client`, `create_product`, `create_invoice_draft`, `update_invoice_draft`, `create_quote_draft`.

There is no tool that issues, voids or deletes documents, records payments, changes settings, restores backups, reads files, or runs SQL or commands. The tool results exclude bank details, private client notes, and logos. The profile and client tools can return tax IDs, and invoice details can include notes that appear on the document.

## If it does not connect

- Use the full path to the program and check that the file has not moved.
- `MCP access is turned off` means the connection works. Turn on access in **AI & MCP**.
- An empty list of clients can mean that the client uses another data folder.
- Messages of the server go to standard error; look in the log of the AI client.
