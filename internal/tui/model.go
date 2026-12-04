// Package tui implements the Bubble Tea terminal user interface for the
// DobotLink digital twin.
//
// The interface is divided into five regions:
//   A - Main 3D view (wireframe robot model)
//   B - Joint telemetry (J1-J4)
//   C - Cartesian position (X/Y/Z/R)
//   D - Connection status
//   E - Control panel
package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"dobotlink-linux/internal/bridge"
	"dobotlink-linux/internal/config"
	"dobotlink-linux/internal/kinematics"
	"dobotlink-linux/internal/renderer"
	"dobotlink-linux/internal/renderer/mesh"
	"dobotlink-linux/internal/robot"
	"dobotlink-linux/internal/simulation"
)

// Msg types
type tickMsg struct{ time.Time }
type telemetryMsg struct {
	state *robot.State
	err   error
}
type connectedMsg struct{}
type disconnectedMsg struct{}

// Model is the Bubble Tea model.
type Model struct {
	cfg   config.Config
	state robot.State

	// Components
	bridgeClient *bridge.Client
	simulator    *simulation.Simulator
	render       *renderer.Renderer
	cam          *renderer.Camera
	scene        *renderer.Scene

	// UI
	width  int
	height int
	demo   bool

	// Input
	editingJoint int   // -1 when not editing
	sliderValue  string

	// Lifecycle
	quitting bool
}

// NewModel creates a new TUI model.
func NewModel(cfg config.Config) *Model {
	r := renderer.NewRenderer(80, 24)
	cam := renderer.NewCamera(80, 24)
	scene := renderer.NewScene()

	// Load Collada meshes
	meshes := loadMeshes()
	for _, me := range meshes {
		scene.AddMesh(me.mesh, renderer.Ident())
	}

	state := robot.NewState()
	state.SerialPort = cfg.SerialPort
	state.BridgeURL = cfg.BridgeURL
	state.Mode = robot.SimulationMode

	sim := simulation.New(state)

	var bc *bridge.Client
	if !cfg.DemoMode {
		bc = bridge.NewClient(cfg.BridgeURL, cfg.SerialPort)
	}

	return &Model{
		cfg:          cfg,
		state:        state,
		bridgeClient: bc,
		simulator:    sim,
		render:       r,
		cam:          cam,
		scene:        scene,
		demo:         cfg.DemoMode,
		editingJoint: -1,
	}
}

// Init initializes the Bubble Tea program.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		func() tea.Msg { return tickMsg{time.Now()} },
		m.telemetryCmd(),
	)
}

// Update handles messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		cmd := m.updateKey(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.render.Resize(msg.Width, msg.Height)
		m.cam.SetAspect(msg.Width, msg.Height)
		return m, nil
	case tickMsg:
		if m.demo {
			m.simulator.Step()
			m.state = m.simulator.State()
		}
		return m, func() tea.Msg { return tickMsg{time.Now()} }
	case telemetryMsg:
		if msg.err != nil {
			m.state.Error = msg.err
			m.state.Connected = false
			m.state.Connecting = false
			return m, m.reconnectCmd()
		}
		if msg.state != nil {
			m.state = *msg.state
			m.state.LastUpdate = time.Now()
			m.state.Stale = m.state.IsStale()
		}
		return m, m.telemetryCmd()
	case connectedMsg:
		m.state.Connected = true
		m.state.Connecting = false
		m.state.Error = nil
		return m, m.telemetryCmd()
	case disconnectedMsg:
		m.state.Connected = false
		m.state.Connecting = false
		return m, m.reconnectCmd()
	}
	return m, nil
}

// View renders the full TUI.
func (m *Model) View() tea.View {
	if m.quitting {
		return tea.View{Content: ""}
	}

	var b strings.Builder

	// Region D - Connection status (top)
	b.WriteString(m.viewStatus())
	b.WriteString("\n")

	// Main area: Region A (3D view) left, Regions B+C (telemetry) right
	mainArea := m.viewMainArea()
	b.WriteString(mainArea)
	b.WriteString("\n")

	// Region E - Control panel (bottom)
	b.WriteString(m.viewControls())
	b.WriteString("\n")

	return tea.View{Content: b.String()}
}

func (m *Model) updateKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "q", "ctrl+c":
		m.quitting = true
		return tea.Quit
	case "up", "k":
		if m.editingJoint < 0 {
			// Select previous device (simplified)
		}
	case "down", "j":
		if m.editingJoint < 0 {
			// Select next device (simplified)
		}
	case "left", "h":
		if m.editingJoint >= 0 {
			return m.adjustJoint(-1)
		}
	case "right", "l":
		if m.editingJoint >= 0 {
			return m.adjustJoint(1)
		}
	case "enter":
		if m.editingJoint >= 0 {
			return m.confirmJoint()
		} else if m.demo {
			m.editingJoint = (m.editingJoint + 1) % 5
			m.sliderValue = fmt.Sprintf("%.1f", m.state.Joints()[m.editingJoint])
		}
	case "esc":
		if m.editingJoint >= 0 {
			m.editingJoint = -1
			m.sliderValue = ""
		}
	case "e":
		if m.demo && m.editingJoint < 0 {
			m.editingJoint = 0
			m.sliderValue = fmt.Sprintf("%.1f", m.state.Joints()[0])
		}
	case "r":
		if m.demo {
			m.simulator.Reset()
		}
	case "d":
		if !m.demo {
			m.demo = true
			m.state.Mode = robot.SimulationMode
			m.state.Connected = false
		} else {
			m.demo = false
			m.state.Mode = robot.PhysicalMode
		}
	case " ":
		if !m.demo {
			return m.telemetryCmd()
		}
	case "1", "2", "3", "4", "5":
		if !m.demo && m.editingJoint < 0 {
			idx := int(msg.String()[0] - '1')
			if idx < 5 {
				m.editingJoint = idx
				m.sliderValue = fmt.Sprintf("%.1f", m.state.Joints()[idx])
			}
		}
	}

	// Digit input while editing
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

	return nil
}

func (m *Model) adjustJoint(delta int) tea.Cmd {
	if m.editingJoint < 0 || m.editingJoint >= 5 {
		return nil
	}
	joints := robot.AllJoints()
	j := joints[m.editingJoint]
	step := j.Step * float64(delta)
	newVal := j.Clamp(m.state.Joints()[m.editingJoint] + step)

	if m.demo {
		m.simulator.SetJoint(m.editingJoint, newVal)
		return nil
	}

	// Physical mode: bridge doesn't expose a move-joint WebSocket method
	// Commands would go through the bridge's POST /command endpoint
	return nil
}

func (m *Model) confirmJoint() tea.Cmd {
	if m.editingJoint < 0 {
		return nil
	}
	val, err := strconv.ParseFloat(m.sliderValue, 64)
	if err != nil {
		m.editingJoint = -1
		m.sliderValue = ""
		return nil
	}
	joints := robot.AllJoints()
	j := joints[m.editingJoint]
	val = j.Clamp(val)

	if m.demo {
		m.simulator.SetJoint(m.editingJoint, val)
	}

	m.editingJoint = -1
	m.sliderValue = ""
	return nil
}

func (m *Model) telemetryCmd() tea.Cmd {
	return func() tea.Msg {
		if m.demo {
			return telemetryMsg{state: &m.state, err: nil}
		}
		if m.bridgeClient == nil || !m.bridgeClient.Connected() {
			if err := m.bridgeClient.Connect(); err != nil {
				return telemetryMsg{state: nil, err: err}
			}
		}
		state, err := m.bridgeClient.GetPose()
		if err != nil {
			return telemetryMsg{state: nil, err: err}
		}
		return telemetryMsg{state: state, err: nil}
	}
}

func (m *Model) reconnectCmd() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(2 * time.Second)
		return connectedMsg{}
	}
}

func tick() tea.Msg {
	return tickMsg{time.Now()}
}

// loadMeshes loads Collada meshes for the digital twin.
func loadMeshes() []meshEntry {
	specs := []string{
		"app/dist/models/magician/magicianBase.dae",
		"app/dist/models/magician/magicianLink1.dae",
		"app/dist/models/magician/magicianLink2.dae",
		"app/dist/models/magician/magicianLink3.dae",
		"app/dist/models/magician/magicianLink4.dae",
		"app/dist/models/magician/magicianGripper.dae",
		"app/dist/models/magician/magicianSuctionCup.dae",
	}

	var result []meshEntry
	for _, path := range specs {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		me, err := mesh.LoadMesh(f)
		f.Close()
		if err != nil {
			continue
		}
		result = append(result, meshEntry{mesh: me})
	}
	return result
}

type meshEntry struct {
	mesh *renderer.Mesh
}

// View helper methods
func (m *Model) viewStatus() string {
	modeStr := "SIMULATION"
	if m.state.Mode == robot.PhysicalMode {
		modeStr = "PHYSICAL"
	}

	connStr := "DISCONNECTED"
	if m.state.Connected {
		connStr = "CONNECTED"
	} else if m.state.Connecting {
		connStr = "CONNECTING..."
	}

	telemetryStr := "STALE"
	if !m.state.Stale && m.state.Connected {
		telemetryStr = "LIVE"
	}

	return fmt.Sprintf(
		" ROBOT: %s  |  SERIAL: %s  |  BRIDGE: %s  |  TELEMETRY: %s  |  MODE: %s ",
		connStr, m.state.SerialPort, m.state.BridgeURL, telemetryStr, modeStr,
	)
}

func (m *Model) viewMainArea() string {
	view3D := m.view3D()
	telemetry := m.viewJoints() + "\n" + m.viewCartesian()
	return view3D + "  " + telemetry
}

func (m *Model) view3D() string {
	if m.width == 0 || m.height == 0 {
		return "  (initializing terminal...)\n"
	}

	m.cam.SetAspect(m.width, m.height)

	// Update scene with forward kinematics
	j := m.state.ToKinematics()
	_ = kinematics.ForwardKinematics(j) // pose computed for future Cartesian display
	// Simplified: apply base transform to all meshes for now
	// Full implementation would use per-link transforms
	transform := kinematicsToMat4(j)
	for i := range m.scene.Meshes {
		m.scene.Meshes[i].Transform = transform
	}

	m.render.Render(m.scene, m.cam)

	var b strings.Builder
	b.WriteString("┌ DOBOT MAGICIAN DIGITAL TWIN ┐\n")
	frame := m.render.String()
	lines := strings.Split(frame, "\n")
	for _, line := range lines {
		if len(line) > 50 {
			line = line[:50]
		}
		b.WriteString("│ ")
		b.WriteString(line)
		b.WriteString(" │\n")
	}
	b.WriteString("└──────────────────────────────┘\n")

	return b.String()
}

func kinematicsToMat4(j kinematics.JointAngles) renderer.Mat4 {
	// Compose the kinematic chain transforms
	t01 := renderer.Trans(0, 0, kinematics.BaseHeight).Mul(renderer.RotZ(j.J1))
	t12 := renderer.Trans(kinematics.L2, 0, 0).Mul(renderer.RotY(j.J2 + kinematics.J2Offset))
	t23 := renderer.Trans(kinematics.L3, 0, 0).Mul(renderer.RotY(j.J3 + kinematics.J3Offset))
	t34 := renderer.Trans(kinematics.L4, 0, 0).Mul(renderer.RotZ(j.J4))

	t02 := t01.Mul(t12)
	t03 := t02.Mul(t23)
	t04 := t03.Mul(t34)

	return t04
}

func (m *Model) viewJoints() string {
	var b strings.Builder
	b.WriteString("┌ JOINTS (deg) ┐\n")
	joints := robot.AllJoints()
	angles := m.state.Joints()
	for i := 0; i < 5 && i < len(joints); i++ {
		j := joints[i]
		val := angles[i]
		bar := m.jointBar(val, j.Min, j.Max, m.editingJoint == i)
		b.WriteString(fmt.Sprintf("│ J%d %-9s %6.1f° %s │\n", i+1, j.Name, val, bar))
	}
	b.WriteString("└──────────────┘\n")
	return b.String()
}

func (m *Model) jointBar(val, min, max float64, editing bool) string {
	const width = 20
	pos := int(((val - min) / (max - min)) * float64(width))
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
				b.WriteString("●")
			} else {
				b.WriteString("○")
			}
		} else {
			b.WriteString("─")
		}
	}
	b.WriteString("]")
	return b.String()
}

func (m *Model) viewCartesian() string {
	var b strings.Builder
	b.WriteString("┌ CARTESIAN (mm) ┐\n")
	b.WriteString(fmt.Sprintf("│ X: %9.1f   │\n", m.state.X))
	b.WriteString(fmt.Sprintf("│ Y: %9.1f   │\n", m.state.Y))
	b.WriteString(fmt.Sprintf("│ Z: %9.1f   │\n", m.state.Z))
	b.WriteString(fmt.Sprintf("│ R: %9.1f°  │\n", m.state.R))
	b.WriteString("└────────────────┘\n")
	return b.String()
}

func (m *Model) viewControls() string {
	var b strings.Builder
	b.WriteString("┌ CONTROLS ┐\n")
	b.WriteString("│ q Quit          │\n")
	b.WriteString("│ j/k Select      │\n")
	b.WriteString("│ 1-5 Edit joint  │\n")
	b.WriteString("│ h/l Adjust      │\n")
	b.WriteString("│ Enter Confirm   │\n")
	b.WriteString("│ Esc Cancel      │\n")
	if m.demo {
		b.WriteString("│ r Reset         │\n")
		b.WriteString("│ d Physical mode │\n")
	} else {
		b.WriteString("│ Space Refresh   │\n")
		b.WriteString("│ d Demo mode     │\n")
	}
	b.WriteString("└─────────────────┘\n")
	return b.String()
}
