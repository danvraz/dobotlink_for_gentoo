// Package simulation implements a virtual robot that runs independently of
// any physical Dobot or bridge connection. It uses the same kinematics and
// state model as physical mode, so the rendering pipeline is identical.
//
// Simulation mode is the default and is safe: no commands are ever sent to
// a physical robot.
package simulation

import (
	"math"
	"math/rand"
	"time"

	"dobotlink-linux/internal/kinematics"
	"dobotlink-linux/internal/robot"
)

// Simulator drives a virtual robot in simulation mode. Joint targets can be
// set by the user; the simulator interpolates toward them smoothly.
type Simulator struct {
	state   robot.State
	target  [5]float64 // target joint angles in degrees
	rng     *rand.Rand
	moving  bool
	last    time.Time
}

// New creates a simulator in the given initial state.
func New(s robot.State) *Simulator {
	return &Simulator{
		state:  s,
		target: anglesToArray(s.Joints()),
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
		last:   time.Now(),
	}
}

func anglesToArray(a []float64) [5]float64 {
	var r [5]float64
	copy(r[:], a)
	return r
}

// State returns the current robot state.
func (sim *Simulator) State() robot.State {
	return sim.state
}

// SetJoint sets the target angle for a joint (degrees).
func (sim *Simulator) SetJoint(index int, degrees float64) {
	if index < 0 || index >= 5 {
		return
	}
	sim.target[index] = degrees
	if sim.state.Joints()[index] != degrees {
		sim.moving = true
	}
}

// SetAllJoints sets target angles for all joints (degrees).
func (sim *Simulator) SetAllJoints(angles []float64) {
	for i, a := range angles {
		if i >= 5 {
			break
		}
		sim.target[i] = a
	}
	sim.moving = true
}

// Reset returns the robot to its home pose.
func (sim *Simulator) Reset() {
	sim.target = [5]float64{0, 20, 7, 0, 0}
	sim.moving = true
}

// Step advances the simulation by one tick, interpolating toward targets.
func (sim *Simulator) Step() {
	sim.StepWithDT(time.Since(sim.last))
}

// StepWithDT advances the simulation by the given duration.
func (sim *Simulator) StepWithDT(d time.Duration) {
	now := time.Now()
	dt := d.Seconds()
	sim.last = now

	const speed = 30.0 // degrees per second
	step := speed * dt

	moving := false
	joints := sim.state.Joints()
	for i := 0; i < 5; i++ {
		current := joints[i]
		target := sim.target[i]
		if math.Abs(current-target) > 0.5 {
			if current < target {
				joints[i] = math.Min(current+step, target)
			} else {
				joints[i] = math.Max(current-step, target)
			}
			moving = true
		}
	}
	sim.state.SetJoints(joints)
	sim.state.Moving = moving

	// Update Cartesian from forward kinematics
	j := sim.state.ToKinematics()
	pose := kinematics.ForwardKinematics(j)
	sim.state.FromPose(pose)
	sim.state.LastUpdate = time.Now()
	sim.state.Stale = false
}

// RandomPose sets a random safe joint configuration.
func (sim *Simulator) RandomPose() {
	for i := 0; i < 4; i++ {
		sim.target[i] = sim.rng.Float64()*180 - 90
	}
	sim.moving = true
}
