package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ihidzhov/invoice/internal/config"
)

type output struct {
	mu sync.Mutex
	bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.Buffer.Write(p)
}

func (o *output) text() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.String()
}

var link = regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/\S+`)

// start runs the application and returns its launch link.
func start(t *testing.T, ctx context.Context, c config.Config) (string, *output, chan error) {
	t.Helper()
	out, done := &output{}, make(chan error, 1)
	go func() { done <- Serve(ctx, c, out) }()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if url := link.FindString(out.text()); url != "" {
			return url, out, done
		}
		select {
		case err := <-done:
			t.Fatalf("stopped early: %v\n%s", err, out.text())
		default:
		}
	}
	t.Fatal("the application did not start")
	return "", nil, nil
}

func finished(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the application did not stop")
	}
}

func freePort(t *testing.T) (net.Listener, int) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listener, listener.Addr().(*net.TCPAddr).Port
}

func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	taken, port := freePort(t) // occupied, so another port must be chosen
	defer taken.Close()
	c := config.Config{DataDir: filepath.Join(t.TempDir(), "Моите данни"), Port: port}
	if err := Stop(ctx, c); !errors.Is(err, ErrNotRunning) {
		t.Errorf("stop without a server: %v", err)
	}
	url, _, done := start(t, ctx, c)
	if strings.Contains(url, fmt.Sprintf(":%d/", port)) {
		t.Errorf("the occupied port was reported: %s", url)
	}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	page, err := browser.Get(url)
	if err != nil || page.StatusCode != http.StatusOK || !strings.HasSuffix(page.Request.URL.Path, "/setup") {
		t.Fatalf("first start: %v %v", page, err)
	}
	page.Body.Close()

	// A second start hands out a link to the running server and ends.
	second := &output{}
	if err := Serve(ctx, c, second); err != nil || !strings.Contains(second.text(), "already running") || link.FindString(second.text()) == "" {
		t.Errorf("second start: %v\n%s", err, second.text())
	}
	if path, err := Backup(ctx, c, ""); err != nil {
		t.Error(err)
	} else if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
	if err := Stop(ctx, c); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	if _, err := os.Stat(instancePath(c)); !os.IsNotExist(err) {
		t.Errorf("instance file remains: %v", err)
	}

	// Restart after an unclean end, then stop with the signal context.
	if err := os.WriteFile(instancePath(c), []byte(`{"port":1,"pid":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(ctx)
	_, _, done = start(t, ctx, c)
	cancel()
	finished(t, done)
}

func TestExplicitPortIsNotReplaced(t *testing.T) {
	taken, port := freePort(t)
	defer taken.Close()
	err := Serve(context.Background(), config.Config{DataDir: t.TempDir(), Port: port, PortExplicit: true}, &output{})
	if err == nil || !strings.Contains(err.Error(), "--port") {
		t.Errorf("got %v", err)
	}
}

func TestReadOnlyFolder(t *testing.T) {
	if os.Getuid() == 0 || os.PathSeparator == '\\' {
		t.Skip("folder permissions do not apply")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := Serve(context.Background(), config.Config{DataDir: filepath.Join(dir, "data"), Port: 8740}, &output{}); err == nil || !strings.Contains(err.Error(), "data") {
		t.Errorf("got %v", err)
	}
}
