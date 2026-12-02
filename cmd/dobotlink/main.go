package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"dobotlink-linux/internal/bridge"
	"dobotlink-linux/internal/monitor"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "dobotlink:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("Usage: dobotlink {serve|open|tui|status|start|stop|launch|install|version}")
		return nil
	}
	switch args[0] {
	case "serve":
		return serve(ctx, args[1:])
	case "open", "tui", "status":
		flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
		socket := flags.String("socket", defaultSocket(), "path to the bridge control socket")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected %s arguments", args[0])
		}
		if args[0] == "status" {
			state, err := monitor.Fetch(ctx, *socket)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(state)
		}
		if args[0] == "open" {
			if err := systemctl(ctx, "start"); err != nil {
				return err
			}
			if app, ok := guiBinary(); ok {
				return runGUI(ctx, app, *socket)
			}
		}
		return monitor.Run(ctx, *socket)
	case "launch":
		raw := ""
		if len(args) == 2 {
			raw = args[1]
		} else if len(args) != 1 {
			return errors.New("expected an empty DobotLink:// activation URL")
		}
		if err := launchURL(raw); err != nil {
			return err
		}
		return systemctl(ctx, "start")
	case "install":
		return install(ctx, args[1:])
	case "start", "stop":
		if len(args) != 1 {
			return fmt.Errorf("unexpected %s arguments", args[0])
		}
		return systemctl(ctx, args[0])
	case "version", "--version":
		fmt.Println("DobotLink Linux", bridge.Version)
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runtimeDirectory() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return fmt.Sprintf("/run/user/%d", os.Getuid())
}

func defaultSocket() string {
	return filepath.Join(runtimeDirectory(), "dobotlink-linux", "control.sock")
}

func guiBinary() (string, bool) {
	candidates := []string{}
	if path := os.Getenv("DOBOTLINK_APP"); path != "" {
		candidates = append(candidates, path)
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "dobotlink-app"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "dobotlink-app"))
	}
	if path, err := exec.LookPath("dobotlink-app"); err == nil {
		candidates = append(candidates, path)
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path, true
		}
	}
	return "", false
}

func runGUI(ctx context.Context, app, socket string) error {
	cmd := exec.CommandContext(ctx, app, "open", "--socket", socket)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDirectory())
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("status window: %w", err)
	}
	return nil
}

func launchURL(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "dobotlink") {
		return errors.New("expected a DobotLink:// activation URL")
	}
	if parsed.Host != "" || (parsed.Path != "" && parsed.Path != "/") || parsed.Opaque != "" {
		return errors.New("expected an empty DobotLink:// activation URL")
	}
	return nil
}

func systemctl(ctx context.Context, action string) error {
	args := []string{"--user", action}
	if action != "daemon-reload" {
		args = append(args, bridge.ServiceName)
	}
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDirectory())
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemd user service %s: %w", action, err)
	}
	slog.Debug("systemd user service action", "action", action)
	return nil
}
