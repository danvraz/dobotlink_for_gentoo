// DobotLink TUI - terminal digital twin and joint controller
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"dobotlink-linux/internal/config"
	"dobotlink-linux/internal/tui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.DefaultConfig()
	demo := flag.Bool("demo", false, "run in demo mode without a Dobot or bridge")
	ws := flag.String("ws", config.DefaultConfig().BridgeURL, "bridge robot WebSocket URL")
	serial := flag.String("serial", config.DefaultConfig().SerialPort, "Dobot serial device")
	flag.Parse()

	cfg.DemoMode = *demo
	if *ws != config.DefaultConfig().BridgeURL {
		cfg.BridgeURL = *ws
	}
	if *serial != config.DefaultConfig().SerialPort {
		cfg.SerialPort = *serial
	}

	model := tui.NewModel(cfg)
	if _, err := tea.NewProgram(model, tea.WithContext(ctx)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dobotlink-tui:", err)
		os.Exit(1)
	}
}
