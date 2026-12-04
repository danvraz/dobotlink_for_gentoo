// Package kinematics provides Dobot Magician-specific kinematic parameters
// and chain definitions.
package kinematics

// Chain describes the Dobot Magician kinematic chain: four driven joints
// with their axes, zero offsets, and link lengths.
var Chain = KinematicChain{
	BaseHeight: BaseHeight,
	Links: []Link{
		{Name: "J1 Base", Axis: AxisZ, Length: 0, Offset: 0},
		{Name: "J2 Shoulder", Axis: AxisY, Length: L2, Offset: J2Offset},
		{Name: "J3 Elbow", Axis: AxisY, Length: L3, Offset: J3Offset},
		{Name: "J4 Wrist", Axis: AxisZ, Length: L4, Offset: 0},
	},
}

// Axis is a rotation axis.
type Axis int

const (
	AxisX Axis = iota
	AxisY
	AxisZ
)

// Link describes a single link in the kinematic chain.
type Link struct {
	Name   string
	Axis   Axis
	Length float64 // meters, from parent joint origin to child joint origin
	Offset float64 // radians, zero-angle offset
}

// KinematicChain describes the complete robot chain.
type KinematicChain struct {
	BaseHeight float64
	Links      []Link
}

// JointLimits are the safe Dobot Magician joint ranges in degrees.
var JointLimits = map[string]struct {
	Min, Max, Step float64
}{
	"J1 Base":   {Min: -90, Max: 90, Step: 1},
	"J2 Shoulder": {Min: -20, Max: 85, Step: 1},
	"J3 Elbow":   {Min: -20, Max: 85, Step: 1},
	"J4 Wrist":   {Min: -135, Max: 135, Step: 1},
}

// ClampAngle clamps an angle (degrees) to the safe range for the named joint.
func ClampAngle(joint string, degrees float64) float64 {
	lim, ok := JointLimits[joint]
	if !ok {
		return degrees
	}
	if degrees < lim.Min {
		return lim.Min
	}
	if degrees > lim.Max {
		return lim.Max
	}
	return degrees
}
