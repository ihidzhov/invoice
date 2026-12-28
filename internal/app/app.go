// Package app starts, connects and stops the parts of the application.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/backup"
	"github.com/ihidzhov/invoice/internal/config"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
	"github.com/ihidzhov/invoice/internal/demo"
	"github.com/ihidzhov/invoice/internal/httpui"
	"github.com/ihidzhov/invoice/internal/mcpserver"
)

type workspace struct {
	service *core.Service
	backups *backup.Manager
}

func open(ctx context.Context, c config.Config) (*workspace, error) {
	if err := c.Prepare(); err != nil {
		return nil, err
	}
	db, err := database.Open(ctx, c.DatabasePath())
	if err != nil {
		return nil, fmt.Errorf("open the database %s: %w", c.DatabasePath(), err)
	}
	service := core.New(db)
	return &workspace{service, backup.New(service, c.BackupDir())}, nil
}

func (w *workspace) close() {
	w.backups.Close()
	if err := w.service.DB().Close(); err != nil {
		slog.Error("close the database", "error", err)
	}
}

// listen binds to the loopback interface only.
func listen(c config.Config) (net.Listener, error) {
	var first error
	for offset := range 10 {
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", c.Port+offset))
		if err == nil {
			return listener, nil
		}
		if first == nil {
			first = err
		}
		if c.PortExplicit {
			break
		}
	}
	if errors.Is(first, syscall.EADDRINUSE) || strings.Contains(first.Error(), "Only one usage") {
		return nil, fmt.Errorf("port %d is used by another program; choose another one with --port", c.Port)
	}
	return nil, fmt.Errorf("listen on 127.0.0.1:%d: %w", c.Port, first)
}

// Serve runs the web application until ctx ends or the user quits. When a
// server already runs for the same data, it opens that one instead.
func Serve(ctx context.Context, c config.Config, out io.Writer) error {
	if c.Demo {
		c.DataDir = filepath.Join(c.DataDir, "demo")
	}
	show := func(url string) {
		if c.OpenBrowser {
			err := openBrowser(url)
			if err == nil {
				return
			}
			slog.Warn("the browser could not be opened", "error", err)
		}
		fmt.Fprintf(out, "Open this link within 15 minutes to connect your browser:\n  %s\n", url)
	}
	if url, err := contact(ctx, c, "launch"); err == nil {
		fmt.Fprintln(out, "FastInvoice is already running.")
		show(url)
		return nil
	}
	w, err := open(ctx, c)
	if err != nil {
		return err
	}
	defer w.close()
	if c.Demo {
		if err := demo.Seed(ctx, w.service); err != nil {
			return fmt.Errorf("create the demo workspace: %w", err)
		}
	}
	secret, err := sessionSecret(c)
	if err != nil {
		return err
	}
	listener, err := listen(c)
	if err != nil {
		return err
	}
	defer listener.Close()

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	executable, err := os.Executable()
	if err != nil {
		executable = "fastinvoice"
	}
	options := httpui.Options{Service: w.service, Backups: w.backups, Address: listener.Addr().String(), Session: secret, Demo: c.Demo, Stop: stop, Executable: executable}
	if standard, err := config.DefaultDataDir(); err != nil || os.Getenv("FASTINVOICE_DATA_DIR") != "" || standard != c.DataDir {
		options.DataDir = c.DataDir
	}
	ui, err := httpui.New(options)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	port := listener.Addr().(*net.TCPAddr).Port
	if err := saveInstance(c, port); err != nil {
		slog.Warn("a second start will not find this one", "error", err)
	}
	defer clearInstance(c)

	fmt.Fprintf(out, "FastInvoice %s is running at http://127.0.0.1:%d\nData folder: %s\nPress Ctrl+C or choose Quit FastInvoice in the profile menu to stop.\n", config.Version, port, c.DataDir)
	show(ui.LaunchURL())

	var background sync.WaitGroup
	background.Go(func() { schedule(ctx, w) })
	select {
	case err = <-failed:
	case <-ctx.Done():
		err = nil
	}
	stop()
	grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if shutdownErr := server.Shutdown(grace); shutdownErr != nil {
		slog.Warn("some requests did not finish", "error", shutdownErr)
		server.Close()
	}
	background.Wait()
	fmt.Fprintln(out, "FastInvoice stopped.")
	return err
}

// schedule creates automatic backups while the application runs.
func schedule(ctx context.Context, w *workspace) {
	run := func() {
		owner, err := w.service.LocalContext(ctx, auth.System)
		if err == nil {
			err = w.backups.RunScheduled(owner)
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("automatic backup failed", "error", err)
		}
	}
	timer := time.NewTicker(15 * time.Minute)
	defer timer.Stop()
	for {
		run()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// Stop asks the running server to shut down.
func Stop(ctx context.Context, c config.Config) error {
	_, err := contact(ctx, c, "stop")
	return err
}

// MCP serves one AI client over the given streams.
func MCP(ctx context.Context, c config.Config, in io.ReadCloser, out io.WriteCloser) error {
	w, err := open(ctx, c)
	if err != nil {
		return err
	}
	defer w.close()
	return mcpserver.Serve(ctx, w.service, in, out)
}

// Backup writes a backup to path, or to the backup folder without one.
func Backup(ctx context.Context, c config.Config, path string) (string, error) {
	if _, err := os.Stat(c.DatabasePath()); err != nil {
		return "", fmt.Errorf("there is no workspace in %s", c.DataDir)
	}
	w, err := open(ctx, c)
	if err != nil {
		return "", err
	}
	defer w.close()
	if ctx, err = w.service.LocalContext(ctx, auth.CLI); err != nil {
		return "", err
	}
	if path == "" {
		info, err := w.backups.Create(ctx, "manual")
		return filepath.Join(c.BackupDir(), info.FileName), err
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", err
	}
	_, err = w.backups.WriteFile(ctx, path)
	return path, err
}
