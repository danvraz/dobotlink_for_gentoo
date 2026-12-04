package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// ANSI color constants
const (
	cReset  = "\x1b[0m"
	cBold   = "\x1b[1m"
	cDim    = "\x1b[2m"
	cRed    = "\x1b[31m"
	cGreen  = "\x1b[32m"
	cYellow = "\x1b[33m"
	cBlue   = "\x1b[34m"
	cMagenta= "\x1b[35m"
	cCyan   = "\x1b[36m"
	cWhite  = "\x1b[37m"
	cGrey   = "\x1b[90m"
)

// View renders the TUI.
func (m Model) View() tea.View {
	if m.quitting {
		return tea.View{Content: ""}
	}

	var b strings.Builder

	// Header
	b.WriteString(cBold + cYellow + "DobotLink Terminal Digital Twin" + cReset + "\n")

	modeStr := "demo"
	if m.demo {
		modeStr = cBold + cYellow + "DEMO MODE" + cReset
	} else if m.connected {
		modeStr = cBold + cGreen + "CONNECTED" + cReset
	} else if m.connecting {
		modeStr = cDim + "connecting..." + cReset
	} else {
		modeStr = cBold + cRed + "DISCONNECTED" + cReset
	}
	b.WriteString(fmt.Sprintf("  Mode: %s    Bridge: ws://localhost:9090\n", modeStr))
	b.WriteString("\n")

	// Layout: sidebar + main
	sidebar := m.viewSidebar()
	main := m.viewJoints()

	sideWidth := 35
	if m.width > 80 {
		sideWidth = 40
	}
	if m.width < 60 {
		sideWidth = m.width - 2
	}

	side := padRight(sidebar, sideWidth)
	mainCol := padRight(main, m.width-sideWidth-2)

	b.WriteString(joinRows(side, mainCol))
	b.WriteString("\n")

	// Footer help
	b.WriteString("\n")
	b.WriteString(cDim + m.viewHelp() + cReset)

	return tea.View{Content: b.String()}
}

// joinRows combines two multi-line strings side by side.
func joinRows(left, right string) string {
	lLines := strings.Split(left, "\n")
	rLines := strings.Split(right, "\n")
	max := len(lLines)
	if len(rLines) > max {
		max = len(rLines)
	}
	var b strings.Builder
	for i := 0; i < max; i++ {
		var l, r string
		if i < len(lLines) {
			l = lLines[i]
		}
		if i < len(rLines) {
			r = rLines[i]
		}
		b.WriteString(l)
		b.WriteString(" ")
		b.WriteString(r)
		if i < max-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func padRight(s string, width int) string {
	// Simple: just return as-is; joinRows handles alignment
	return s
}

func (m Model) viewSidebar() string {
	var b strings.Builder

	b.WriteString(cBold + cCyan + "BRIDGE" + cReset + "\n")
	if m.demo {
		b.WriteString(cYellow + "  demo mode (no hardware)" + cReset + "\n")
	} else if m.connected {
		b.WriteString(cGreen + "  online" + cReset)
		if !m.lastUpdate.IsZero() {
			age := time.Since(m.lastUpdate).Round(time.Second)
			b.WriteString(fmt.Sprintf("  (pose %s ago)", age))
		}
		b.WriteString("\n")
	} else if m.connecting {
		b.WriteString(cDim + "  connecting..." + cReset + "\n")
	} else {
		b.WriteString(cRed + "  offline" + cReset)
		if m.wsErr != nil {
			b.WriteString("  " + m.wsErr.Error())
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString(cBold + cCyan + "DEVICES" + cReset + "\n")
	if len(m.devices) == 0 {
		b.WriteString("  no devices found\n")
	} else {
		for i, d := range m.devices {
			prefix := "  "
			if i == m.selected {
				prefix = cBold + cYellow + "▸ " + cReset
			}
			status := d.Status
			statusStr := cRed + "[" + status + "]" + cReset
			if status == "connected" {
				statusStr = cGreen + "[" + status + "]" + cReset
			}
			b.WriteString(prefix + d.PortName + " " + statusStr)
			if d.Description != "" {
				b.WriteString(" " + d.Description)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n")

	b.WriteString(cBold + cCyan + "POSE" + cReset + "\n")
	p := m.pose
	if p != nil {
		b.WriteString(fmt.Sprintf("  X %8.1f  Y %8.1f\n", p.X, p.Y))
		b.WriteString(fmt.Sprintf("  Z %8.1f  R %8.1f\n", p.Z, p.R))
	} else {
		b.WriteString("  no pose data\n")
	}
	b.WriteString("\n")

	if len(m.devices) > 0 {
		d := m.selectedDevice()
		b.WriteString(cBold + cCyan + "SELECTED" + cReset + "\n")
		b.WriteString(fmt.Sprintf("  %s (%s)\n", d.PortName, d.Description))
		if d.Model != "" {
			b.WriteString(fmt.Sprintf("  model: %s\n", d.Model))
		}
	}

	return b.String()
}

func (m Model) viewJoints() string {
	var b strings.Builder

	b.WriteString(cBold + cCyan + "JOINTS  (4-DOF)" + cReset + "\n")
	b.WriteString("\n")

	for i := 0; i < JointCount; i++ {
		lim := jointLimits[i]
		val := m.jointAngles[i]
		editing := m.editingJoint == i

		name := fmt.Sprintf("J%d %s", i+1, jointNames[i])
		if editing {
			name = cBold + cYellow + name + cReset
		} else {
			name = cWhite + name + cReset
		}

		s := slider(i, val, lim.min, lim.max, lim.step, editing)

		angle := cYellow + fmt.Sprintf("%6.1f°", val) + cReset

		var tag string
		if i == J5 {
			tag = cDim + "(display only)" + cReset
		} else if m.demo {
			tag = cYellow + "demo" + cReset
		} else if m.connected {
			tag = cGreen + "live" + cReset
		} else {
			tag = cRed + "offline" + cReset
		}

		line := fmt.Sprintf("  %s  %s  %s  %s", name, s, angle, tag)
		if editing {
			line = cBold + cYellow + "▶ " + cReset + line
			if m.sliderValue != "" {
				line += fmt.Sprintf("  %s[value: %s]%s", cDim, m.sliderValue, cReset)
			}
		}
		b.WriteString(line + "\n")
	}

	b.WriteString("\n")

	return b.String()
}

func (m Model) viewHelp() string {
	var lines []string
	lines = append(lines, "q Quit")
	lines = append(lines, "j/k Select device   ↑/↓")
	lines = append(lines, "1-5 / e Edit joint slider")
	lines = append(lines, "h/l Adjust value   ←/→")
	lines = append(lines, "Enter Confirm   Esc Cancel")
	if m.demo {
		lines = append(lines, "r Reset angles   d Exit demo")
	} else {
		lines = append(lines, "Space Refresh   d Demo mode")
	}
	return strings.Join(lines, "    ")
}

// slider renders a horizontal slider for a joint angle.
func slider(joint int, value, min, max, step float64, editing bool) string {
	const width = 26
	pos := int(((value - min) / (max - min)) * float64(width))
	if pos < 0 {
		pos = 0
	}
	if pos > width {
		pos = width
	}

	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < width; i++ {
		if i == pos {
			if editing {
				b.WriteString(cYellow + "●" + cReset)
			} else {
				b.WriteString(cCyan + "○" + cReset)
			}
		} else {
			b.WriteString(cGrey + "─" + cReset)
		}
	}
	b.WriteString("]")
	return b.String()
}
