package monitor

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func Run(ctx context.Context, socket string) error {
	state := model{
		ctx: ctx, socket: socket,
		width: 80, height: 24, refreshing: true,
		color: os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
	}
	_, err := tea.NewProgram(state, tea.WithContext(ctx)).Run()
	return err
}

type model struct {
	ctx        context.Context
	socket     string
	width      int
	height     int
	selected   int
	refreshing bool
	status     Status
	err        error
	color      bool
	catppuccin bool
}

type snapshot struct {
	status Status
	err    error
}

type refreshTick struct{}

func (m model) fetch() tea.Cmd {
	return func() tea.Msg {
		status, err := Fetch(m.ctx, m.socket)
		return snapshot{status, err}
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return refreshTick{} })
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.fetch(), tick())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case refreshTick:
		if !m.refreshing {
			m.refreshing = true
			return m, tea.Batch(m.fetch(), tick())
		}
		return m, tick()
	case snapshot:
		m.refreshing = false
		m.err = msg.err
		if msg.err == nil {
			m.setSnapshot(msg.status)
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "r":
			if !m.refreshing {
				m.refreshing = true
				return m, m.fetch()
			}
		case "t":
			m.catppuccin = !m.catppuccin
		case "up", "k":
			m.selected = max(0, m.selected-1)
		case "down", "j":
			m.selected = min(max(0, len(m.status.Ports)-1), m.selected+1)
		}
	}
	return m, nil
}

func (m *model) setSnapshot(status Status) {
	var selectedName string
	if len(m.status.Ports) > 0 {
		selectedName = m.status.Ports[m.selected].Name
	}
	m.status = status
	m.selected = min(m.selected, max(0, len(status.Ports)-1))
	for i, port := range status.Ports {
		if selectedName == port.Name {
			m.selected = i
			break
		}
	}
}

type palette struct {
	title string
	dim   string
	good  string
	warn  string
}

var (
	tokyoNight = palette{"122;162;247", "151;160;184", "158;206;106", "247;118;142"}
	mocha      = palette{"203;166;247", "166;173;200", "166;227;161", "243;139;168"}
)

func (m model) View() tea.View {
	p := tokyoNight
	if m.catppuccin {
		p = mocha
	}
	var lines []string
	add := func(value, shade string) {
		value = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, value)
		if m.width > 2 {
			value = " " + ansi.Truncate(value, m.width-2, "…")
		} else {
			value = ansi.Truncate(value, max(0, m.width), "")
		}
		if m.color && shade != "" {
			value = "\x1b[38;2;" + shade + "m" + value + "\x1b[0m"
		}
		lines = append(lines, value)
	}
	add("DobotLink Linux", p.title)
	switch {
	case m.err != nil:
		add("OFFLINE  Start dobotlink.service to connect", p.warn)
		if m.height >= 6 {
			add(m.err.Error(), p.dim)
		}
	case m.status.Version == "":
		add("Connecting to local bridge…", p.dim)
	default:
		add("ONLINE  ·  v"+m.status.Version, p.good)
		if m.height >= 13 && m.status.LabVersion != "" {
			add("Lab protocol  "+m.status.LabVersion, p.dim)
		}
		if m.height >= 13 {
			if m.status.InitializationWrites {
				add("Initialization writes enabled", p.warn)
			} else {
				add("Read-only device mode", p.dim)
			}
		}
		if len(m.status.Ports) == 0 {
			add("No Dobot devices discovered", p.dim)
		} else {
			m.devices(add, p)
		}
	}
	if m.height > 0 && len(lines) >= m.height {
		lines = lines[:m.height-1]
	}
	keys := "↑/↓ Select   r Refresh   t Theme   q Quit"
	if m.width < 44 {
		keys = "↑↓  r ↻  t Theme  q Quit"
	}
	add(keys, p.dim)
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}

func (m model) devices(add func(string, string), p palette) {
	ports := m.status.Ports
	visible := min(len(ports), 6, max(1, m.height-11))
	first := max(0, m.selected-visible+1)
	selected := ports[m.selected]
	if m.height >= 5 {
		add(fmt.Sprintf("DEVICES  %d/%d", m.selected+1, len(ports)), p.title)
	}
	for i := first; i < first+visible; i++ {
		port := ports[i]
		prefix, shade := "  ", ""
		if i == m.selected {
			prefix, shade = "› ", p.title
		}
		summary := port.Name + "  ·  " + port.Status
		if port.Model != "" {
			summary += "  " + port.Model
		}
		add(prefix+summary, shade)
	}
	if m.height < 8 {
		return
	}
	if m.height >= 11 && selected.Description != "" {
		add(selected.Description, p.dim)
	}
	if selected.Pose == nil {
		add("Waiting for pose telemetry", p.dim)
		return
	}
	title := "POSE"
	if selected.UpdatedAt != nil {
		age := max(0, time.Since(*selected.UpdatedAt)).Truncate(time.Second)
		title += "  ·  " + age.String() + " ago"
	}
	add(title, p.title)
	pose := selected.Pose
	if m.width >= 49 {
		add(fmt.Sprintf("X %7.1f   Y %7.1f   Z %7.1f   R %6.1f", pose.X, pose.Y, pose.Z, pose.R), "")
	} else {
		add(fmt.Sprintf("X %.1f   Y %.1f", pose.X, pose.Y), "")
		add(fmt.Sprintf("Z %.1f   R %.1f", pose.Z, pose.R), "")
	}
	if len(pose.JointAngle) == 4 {
		j := pose.JointAngle
		add(fmt.Sprintf("J1 %.1f  J2 %.1f  J3 %.1f  J4 %.1f", j[0], j[1], j[2], j[3]), p.dim)
	}
}
