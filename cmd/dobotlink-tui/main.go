// DobotLink TUI - terminal digital twin and joint controller
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"dobotlink-linux/internal/tui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	demo := flag.Bool("demo", false, "run in demo mode without a Dobot or bridge")
	ws := flag.String("ws", "ws://localhost:9090/", "bridge robot WebSocket URL")
	flag.Parse()

	model := tui.NewModel(*demo, *ws)
	if _, err := tea.NewProgram(model, tea.WithContext(ctx)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dobotlink-tui:", err)
		os.Exit(1)
	}
	slog.Debug("dobotlink-tui exited")
}
