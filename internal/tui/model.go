package tui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Joint indices
const (
	J1 = iota
	J2
	J3
	J4
	J5
	JointCount
)

var jointNames = []string{"Base", "Shoulder", "Elbow", "Wrist", "Gripper"}

// jointLimits: safe Dobot Magician ranges in degrees.
var jointLimits = []struct {
	min, max, step float64
}{
	{-90, 90, 1},    // J1 Base
	{-20, 85, 1},    // J2 Shoulder
	{-20, 85, 1},    // J3 Elbow
	{-135, 135, 1},  // J4 Wrist / roll
	{0, 100, 1},     // J5 Gripper (display only)
}

// Pose is the Cartesian + joint state from the bridge.
type Pose struct {
	X, Y, Z, R       float64
	JointAngle       []float64
}

// Device is a discovered Dobot serial node.
type Device struct {
	PortName     string
	Description  string
	Status       string // "connected" | "unconnected"
	Model        string
}

// Messages
type wsConnectedMsg struct{}
type wsDisconnectedMsg struct{}
type wsErrorMsg struct{ err error }
type poseMsg struct{ pose Pose }
type devicesMsg struct{ devices []Device }
type tickMsg struct{ time.Time }

// ---- Model ----

type Model struct {
	demo      bool
	wsURL     string

	width  int
	height int

	connected   bool
	connecting  bool
	wsErr       error

	devices []Device
	selected int

	pose       *Pose
	jointAngles [JointCount]float64

	editingJoint int   // -1 = not editing
	sliderValue  string

	lastUpdate time.Time

	quitting bool
}

// NewModel creates a new TUI model.
func NewModel(demo bool, wsURL string) Model {
	return Model{
		demo:        demo,
		wsURL:       wsURL,
		jointAngles: [JointCount]float64{0, 20, 7, 0, 0},
		selected:    0,
		editingJoint: -1,
		lastUpdate:  time.Now(),
	}
}

func (m Model) Init() tea.Cmd {
	if m.demo {
		return tick()
	}
	return tea.Batch(m.connectWS(), tick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.updateKey(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case wsConnectedMsg:
		m.connected = true
		m.connecting = false
		m.wsErr = nil
		return m, tea.Batch(m.fetchVersion(), m.fetchPorts())
	case wsDisconnectedMsg:
		m.connected = false
		m.connecting = false
		return m, m.reconnectWS()
	case wsErrorMsg:
		m.wsErr = msg.err
		m.connecting = false
		return m, m.reconnectWS()
	case poseMsg:
		m.pose = &msg.pose
		ja := msg.pose.JointAngle
		if len(ja) > J1 { m.jointAngles[J1] = ja[0] }
		if len(ja) > J2 { m.jointAngles[J2] = ja[1] }
		if len(ja) > J3 { m.jointAngles[J3] = ja[2] }
		if len(ja) > J4 { m.jointAngles[J4] = ja[3] }
		if len(ja) > J5 { m.jointAngles[J5] = ja[4] }
		m.lastUpdate = time.Now()
		return m, nil
	case devicesMsg:
		m.devices = msg.devices
		if len(m.devices) > 0 && m.selected >= len(m.devices) {
			m.selected = len(m.devices) - 1
		}
		return m, nil
	case tickMsg:
		return m, tick()
	}
	return m, nil
}

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "up", "k":
		if m.editingJoint < 0 && m.selected > 0 {
			m.selected--
		}
	case "down", "j":
		if m.editingJoint < 0 && m.selected < len(m.devices)-1 {
			m.selected++
		}
	case "left", "h":
		if m.editingJoint >= 0 {
			return m.adjustSlider(-1)
		}
	case "right", "l":
		if m.editingJoint >= 0 {
			return m.adjustSlider(1)
		}
	case "enter":
		if m.editingJoint >= 0 {
			if val, err := parseSliderValue(m.sliderValue); err == nil {
				return m.applyJointAngle(m.editingJoint, val)
			}
			m.editingJoint = -1
			m.sliderValue = ""
		} else if m.demo {
			m.editingJoint = (m.editingJoint + 1) % JointCount
			m.sliderValue = fmt.Sprintf("%.1f", m.jointAngles[m.editingJoint])
		}
	case "esc":
		if m.editingJoint >= 0 {
			m.editingJoint = -1
			m.sliderValue = ""
		}
	case "e":
		if m.demo && m.editingJoint < 0 {
			m.editingJoint = 0
			m.sliderValue = fmt.Sprintf("%.1f", m.jointAngles[0])
		}
	case "r":
		if m.demo {
			m.jointAngles = [JointCount]float64{0, 20, 7, 0, 0}
			return m, nil
		}
	case "d":
		if !m.demo {
			m.demo = true
			m.connected = false
			m.jointAngles = [JointCount]float64{0, 20, 7, 0, 0}
			return m, nil
		}
	case " ":
		if !m.demo {
			return m, m.fetchPorts()
		}
	case "1", "2", "3", "4", "5":
		if !m.demo && m.editingJoint < 0 {
			idx := int(msg.String()[0] - '1')
			if idx < JointCount {
				m.editingJoint = idx
				m.sliderValue = fmt.Sprintf("%.1f", m.jointAngles[idx])
			}
		}
	}

	if m.editingJoint >= 0 {
		switch msg.String() {
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", ".", "-":
			if len(m.sliderValue) < 8 {
				m.sliderValue += msg.String()
			}
		case "backspace":
			if len(m.sliderValue) > 0 {
				m.sliderValue = m.sliderValue[:len(m.sliderValue)-1]
			}
		}
	}

	return m, nil
}

func (m Model) adjustSlider(delta int) (tea.Model, tea.Cmd) {
	if m.editingJoint < 0 || m.editingJoint >= JointCount {
		return m, nil
	}
	lim := jointLimits[m.editingJoint]
	val := m.jointAngles[m.editingJoint] + float64(delta)*lim.step
	return m.setJointValue(m.editingJoint, val)
}

func parseSliderValue(s string) (float64, error) {
	var v float64
	_, err := fmt.Sscanf(s, "%f", &v)
	return v, err
}

func (m Model) setJointValue(joint int, val float64) (tea.Model, tea.Cmd) {
	lim := jointLimits[joint]
	if val < lim.min {
		val = lim.min
	}
	if val > lim.max {
		val = lim.max
	}
	m.jointAngles[joint] = val
	if m.demo {
		return m, nil
	}
	return m, m.sendMoveToJoint()
}

func (m Model) applyJointAngle(joint int, val float64) (tea.Model, tea.Cmd) {
	m.editingJoint = -1
	m.sliderValue = ""
	return m.setJointValue(joint, val)
}

func (m Model) selectedDevice() Device {
	if len(m.devices) == 0 {
		return Device{}
	}
	return m.devices[m.selected]
}

func (m Model) sendMoveToJoint() tea.Cmd {
	return func() tea.Msg {
		params := map[string]any{
			"portName": m.selectedDevice().PortName,
			"mode":     float64(2),
			"j1":       m.jointAngles[J1],
			"j2":       m.jointAngles[J2],
			"j3":       m.jointAngles[J3],
			"j4":       m.jointAngles[J4],
		}
		msg := map[string]any{
			"jsonrpc": "2.0",
			"method":  "dobotlink.Magician.MoveToJoint",
			"params":  params,
			"id":      time.Now().UnixNano(),
		}
		data, _ := json.Marshal(msg)

		wsURL := m.wsURL
		if wsURL == "" {
			wsURL = "ws://localhost:9090/"
		}
		u, err := url.Parse(wsURL)
		if err != nil {
			return wsErrorMsg{err: err}
		}

		// We need a persistent WS connection. For simplicity, open a fresh
		// connection per command (the bridge accepts one request per WS).
		conn, _, err := defaultDial(u.String())
		if err != nil {
			return wsErrorMsg{err: err}
		}
		defer conn.Close()
		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if err := conn.WriteMessage(1, data); err != nil {
			return wsErrorMsg{err: err}
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, reply, err := conn.ReadMessage()
		if err != nil {
			return wsErrorMsg{err: err}
		}
		_ = reply
		return nil
	}
}

func (m Model) connectWS() tea.Cmd {
	return func() tea.Msg {
		if m.demo {
			return wsConnectedMsg{}
		}
		u := m.wsURL
		if u == "" {
			u = "ws://localhost:9090/"
		}
		conn, _, err := defaultDial(u)
		if err != nil {
			return wsErrorMsg{err: fmt.Errorf("connect: %w", err)}
		}
		defer conn.Close()

		// Send GetVersion + ShowAvailablePorts
		for _, method := range []string{"dobotlink.api.GetVersion", "dobotlink.api.ShowAvailablePorts"} {
			msg := map[string]any{"jsonrpc": "2.0", "method": method, "id": 1}
			data, _ := json.Marshal(msg)
			conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if err := conn.WriteMessage(1, data); err != nil {
				return wsErrorMsg{err: fmt.Errorf("send: %w", err)}
			}
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, reply, err := conn.ReadMessage()
			if err != nil {
				return wsErrorMsg{err: fmt.Errorf("recv: %w", err)}
			}
			_ = reply
		}
		return wsConnectedMsg{}
	}
}

func (m Model) reconnectWS() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(2 * time.Second)
		return wsConnectedMsg{}
	}
}

func (m Model) fetchVersion() tea.Cmd { return nil }
func (m Model) fetchPorts() tea.Cmd { return nil }

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg{t}
	})
}
