// Command fastinvoice is a local invoicing application.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	_ "time/tzdata" // Windows has no timezone database that Go can read

	"github.com/ihidzhov/invoice/internal/app"
	"github.com/ihidzhov/invoice/internal/config"
)

const usage = `FastInvoice - invoicing on your own computer

Usage:
  fastinvoice [serve] [options]   Start the application and open the browser
  fastinvoice stop                Stop the running application
  fastinvoice backup [file.zip]   Write a backup
  fastinvoice mcp                 Serve an AI client over standard input and output
  fastinvoice version             Show the version
  fastinvoice help                Show this help

Options for serve:
  --no-browser       Print the link instead of opening the browser
  --port number      Use exactly this port (default: 8740, or the next free one)
  --demo             Use a separate workspace with sample records

Options for every command:
  --data-dir path    Use another data folder (also: FASTINVOICE_DATA_DIR)
`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	executable, _ := os.Executable()
	clicked := fromIcon(executable, os.Args[1:])
	var err error
	if clicked && inAppBundle(executable) {
		err = detach(executable)
	} else {
		err = run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fastinvoice:", err)
		if clicked || os.Getenv(iconEnv) != "" {
			showError(err.Error())
		}
		cancel()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.ReadCloser, stdout io.WriteCloser, stderr io.Writer) error {
	// Standard output belongs to the MCP protocol, so logs never go there.
	slog.SetDefault(slog.New(slog.NewTextHandler(stderr, nil)))
	command := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("fastinvoice "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	c := config.Config{Port: config.DefaultPort, OpenBrowser: true}
	flags.StringVar(&c.DataDir, "data-dir", "", "")
	var noBrowser, version bool
	if command == "serve" {
		flags.BoolVar(&noBrowser, "no-browser", false, "")
		flags.IntVar(&c.Port, "port", c.Port, "")
		flags.BoolVar(&c.Demo, "demo", false, "")
		flags.BoolVar(&version, "version", false, "")
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		command = "help"
	} else if err != nil {
		return fmt.Errorf("%w (see fastinvoice help)", err)
	}
	if version {
		command = "version"
	}
	if maximum := map[string]int{"backup": 1}[command]; flags.NArg() > maximum {
		return fmt.Errorf("unexpected argument %q (see fastinvoice help)", flags.Arg(maximum))
	}
	c.OpenBrowser = !noBrowser
	flags.Visit(func(f *flag.Flag) { c.PortExplicit = c.PortExplicit || f.Name == "port" })
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("--port must be from 1 to 65535")
	}
	var err error
	if c.DataDir == "" {
		c.DataDir, err = config.DefaultDataDir()
	} else {
		c.DataDir, err = filepath.Abs(c.DataDir)
	}
	if err != nil {
		return err
	}
	switch command {
	case "serve":
		return app.Serve(ctx, c, stdout)
	case "mcp":
		return app.MCP(ctx, c, stdin, stdout)
	case "stop":
		if err := app.Stop(ctx, c); err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "FastInvoice is stopping.")
	case "backup":
		var path string
		if path, err = app.Backup(ctx, c, flags.Arg(0)); err == nil {
			_, err = fmt.Fprintln(stdout, "Backup saved:", path)
		}
	case "version":
		_, err = fmt.Fprintf(stdout, "fastinvoice %s %s/%s\n", config.Version, runtime.GOOS, runtime.GOARCH)
	case "help":
		_, err = fmt.Fprint(stdout, usage)
	default:
		return fmt.Errorf("unknown command %q (see fastinvoice help)", command)
	}
	return err
}
