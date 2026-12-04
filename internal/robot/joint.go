// Package robot defines joint types and limits.
package robot

import (
	"dobotlink-linux/internal/kinematics"
)

// Device is a discovered Dobot serial node.
type Device struct {
	PortName    string
	Description string
	Status      string // "connected" | "unconnected"
	Model       string
}

// Joint represents a single robot joint.
type Joint struct {
	Index   int
	Name    string
	Axis    string // "X", "Y", or "Z"
	Angle   float64 // degrees
	Min     float64 // degrees
	Max     float64 // degrees
	Step    float64 // degrees
	Moving  bool
	Enabled bool // true when this joint can be commanded
}

// AllJoints returns the standard Dobot Magician joint definitions.
func AllJoints() []Joint {
	return []Joint{
		{Index: 0, Name: "BASE", Axis: "Z", Min: -90, Max: 90, Step: 1, Enabled: true},
		{Index: 1, Name: "SHOULDER", Axis: "Y", Min: -20, Max: 85, Step: 1, Enabled: true},
		{Index: 2, Name: "ELBOW", Axis: "Y", Min: -20, Max: 85, Step: 1, Enabled: true},
		{Index: 3, Name: "WRIST", Axis: "Z", Min: -135, Max: 135, Step: 1, Enabled: true},
		{Index: 4, Name: "GRIPPER", Axis: "Z", Min: 0, Max: 100, Step: 1, Enabled: false},
	}
}

// Clamp clamps an angle to the joint's safe range.
func (j Joint) Clamp(angle float64) float64 {
	if angle < j.Min {
		return j.Min
	}
	if angle > j.Max {
		return j.Max
	}
	return angle
}

// ToKinematics converts a slice of joint angles (degrees) to kinematics.JointAngles (radians).
func ToKinematics(angles []float64) kinematics.JointAngles {
	var j kinematics.JointAngles
	if len(angles) > 0 {
		j.J1 = kinematics.Radians(angles[0])
	}
	if len(angles) > 1 {
		j.J2 = kinematics.Radians(angles[1])
	}
	if len(angles) > 2 {
		j.J3 = kinematics.Radians(angles[2])
	}
	if len(angles) > 3 {
		j.J4 = kinematics.Radians(angles[3])
	}
	return j
}
