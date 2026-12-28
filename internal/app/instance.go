package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ihidzhov/invoice/internal/config"
	"github.com/ihidzhov/invoice/internal/httpui"
)

// ErrNotRunning means that no server answers for a data folder.
var ErrNotRunning = errors.New("FastInvoice is not running")

type instance struct {
	Port int `json:"port"`
	PID  int `json:"pid"`
}

func instancePath(c config.Config) string { return filepath.Join(c.DataDir, "instance.json") }

func saveInstance(c config.Config, port int) error {
	body, err := json.Marshal(instance{port, os.Getpid()})
	if err != nil {
		return err
	}
	return os.WriteFile(instancePath(c), body, 0o600)
}

// clearInstance removes the file unless another process has replaced it.
func clearInstance(c config.Config) {
	var i instance
	if body, err := os.ReadFile(instancePath(c)); err == nil && json.Unmarshal(body, &i) == nil && i.PID == os.Getpid() {
		os.Remove(instancePath(c))
	}
}

// sessionSecret returns the private key of this installation. Whoever can read
// the data folder can open the workspace, so the key adds no new exposure.
func sessionSecret(c config.Config) (string, error) {
	path := filepath.Join(c.DataDir, "session.key")
	secret := rand.Text() + rand.Text()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = file.WriteString(secret)
		return secret, errors.Join(err, file.Close())
	} else if !errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("create the session key: %w", err)
	}
	// Another start may be writing the file at this moment.
	for range 20 {
		body, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read the session key: %w", err)
		}
		if len(body) >= 32 {
			return string(body), nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "", fmt.Errorf("%s is damaged; delete it and start again", path)
}

// contact sends one authenticated command to the running server, if any.
func contact(ctx context.Context, c config.Config, action string) (string, error) {
	body, err := os.ReadFile(instancePath(c))
	var i instance
	if err != nil || json.Unmarshal(body, &i) != nil || i.Port <= 0 {
		return "", ErrNotRunning
	}
	secret, err := os.ReadFile(filepath.Join(c.DataDir, "session.key"))
	if err != nil {
		return "", ErrNotRunning
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/-/control/%s", i.Port, action), nil)
	if err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	request.Header.Set("X-FastInvoice-Time", stamp)
	request.Header.Set("X-FastInvoice-Auth", httpui.ControlToken(string(secret), action, stamp))
	// Never through a proxy: the request must stay on this computer.
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return "", ErrNotRunning
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 1<<12))
	if err != nil || response.StatusCode != http.StatusOK {
		return "", ErrNotRunning // another program uses the port now
	}
	if action == "launch" && !strings.HasPrefix(string(answer), fmt.Sprintf("http://127.0.0.1:%d/", i.Port)) {
		return "", ErrNotRunning
	}
	return string(answer), nil
}

func openBrowser(url string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", url)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}
