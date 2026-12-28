package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The test binary acts as the application when this variable is set.
const asApplication = "FASTINVOICE_TEST_RUN"

func TestMain(m *testing.M) {
	if os.Getenv(asApplication) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func command(t *testing.T, dir string, args ...string) *exec.Cmd {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(executable, args...)
	c.Env = append(os.Environ(), asApplication+"=1", "FASTINVOICE_DATA_DIR="+dir)
	return c
}

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args string
		want string
		fail bool
	}{{"version", "fastinvoice ", false}, {"--version", "fastinvoice ", false}, {"help", "Usage:", false}, {"stop", "not running", true}, {"backup", "no workspace", true},
		{"nonsense", "unknown command", true}, {"serve --port 0", "--port", true}, {"mcp extra", "unexpected argument", true}, {"--nope", "not defined", true}} {
		out, err := command(t, t.TempDir(), strings.Fields(c.args)...).CombinedOutput()
		if (err != nil) != c.fail || !strings.Contains(string(out), c.want) {
			t.Errorf("%s: %v\n%s", c.args, err, out)
		}
	}
}

// A real client talks to a real process, so anything but protocol messages on
// standard output would fail here.
func TestMCPOverStandardIO(t *testing.T) {
	ctx := context.Background()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: command(t, t.TempDir(), "mcp")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) == 0 {
		t.Fatalf("tools: %v", err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_clients"})
	if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "turned off") {
		t.Errorf("a new workspace must refuse access: %+v, %v", result, err)
	}
}
