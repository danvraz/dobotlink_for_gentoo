// Package robot defines the authoritative robot state model used by the
// digital twin. It is independent of communication and rendering.
package robot

import (
	"time"

	"dobotlink-linux/internal/kinematics"
)

// State is the complete robot state. It is the single source of truth for
// the digital twin, whether in simulation or physical mode.
type State struct {
	// Connection
	Connected   bool
	Connecting  bool
	SerialPort  string
	BridgeURL   string
	Error       error
	LastUpdate  time.Time
	Stale       bool // true when telemetry is older than the staleness threshold

	// Joint angles in degrees (the units the bridge and user expect)
	J1 float64 // base
	J2 float64 // shoulder
	J3 float64 // elbow
	J4 float64 // wrist
	J5 float64 // gripper / roll (display only)

	// Cartesian end-effector position in millimeters
	X, Y, Z float64
	R       float64 // end-effector rotation in degrees

	// Mode
	Mode Mode // Simulation or Physical

	// Motion
	Moving bool // true when the robot is actively moving
}

// Mode is the robot operating mode.
type Mode int

const (
	// SimulationMode does not send commands to the physical robot.
	SimulationMode Mode = iota
	// PhysicalMode reads and commands the physical robot.
	PhysicalMode
)

// String returns a human-readable mode name.
func (m Mode) String() string {
	switch m {
	case SimulationMode:
		return "SIMULATION"
	case PhysicalMode:
		return "PHYSICAL"
	default:
		return "UNKNOWN"
	}
}

// Joints returns all five joint angles as a slice in degrees.
func (s State) Joints() []float64 {
	return []float64{s.J1, s.J2, s.J3, s.J4, s.J5}
}

// SetJoints sets all five joint angles in degrees.
func (s *State) SetJoints(angles []float64) {
	if len(angles) > 0 {
		s.J1 = angles[0]
	}
	if len(angles) > 1 {
		s.J2 = angles[1]
	}
	if len(angles) > 2 {
		s.J3 = angles[2]
	}
	if len(angles) > 3 {
		s.J4 = angles[3]
	}
	if len(angles) > 4 {
		s.J5 = angles[4]
	}
}

// ToKinematics converts the state's joint angles (degrees) to kinematics
// JointAngles (radians) for forward kinematics computation.
func (s State) ToKinematics() kinematics.JointAngles {
	return kinematics.JointAngles{
		J1: kinematics.Radians(s.J1),
		J2: kinematics.Radians(s.J2),
		J3: kinematics.Radians(s.J3),
		J4: kinematics.Radians(s.J4),
	}
}

// FromPose updates the Cartesian fields from a kinematics.Pose (meters -> mm).
func (s *State) FromPose(p kinematics.Pose) {
	s.X = p.X * 1000
	s.Y = p.Y * 1000
	s.Z = p.Z * 1000
	s.R = kinematics.Degrees(p.R)
}

// NewState creates a default robot state in simulation mode.
func NewState() State {
	return State{
		Mode:       SimulationMode,
		SerialPort: "/dev/ttyACM0",
		BridgeURL:  "ws://localhost:9090/",
		J1:         0,
		J2:         20,
		J3:         7,
		J4:         0,
		J5:         0,
	}
}

// StaleThreshold is how old telemetry can be before it is considered stale.
const StaleThreshold = 5 * time.Second

// IsStale returns true if the last telemetry update is older than the threshold.
func (s State) IsStale() bool {
	return time.Since(s.LastUpdate) > StaleThreshold
}
