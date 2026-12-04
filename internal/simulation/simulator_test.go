package simulation

import (
	"math"
	"testing"
	"time"

	"dobotlink-linux/internal/robot"
)

func TestSimulatorNew(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	if sim == nil {
		t.Fatal("New() returned nil")
	}

	state := sim.State()
	if state.Mode != robot.SimulationMode {
		t.Errorf("Mode = %v, want SimulationMode", state.Mode)
	}
}

func TestSimulatorSetJoint(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	// Set J1 to 45 degrees
	sim.SetJoint(0, 45)
	// Step with 0.1s dt; at 30 deg/s, 2 seconds = 60 deg movement, enough to reach 45
	for i := 0; i < 20; i++ {
		sim.StepWithDT(100 * time.Millisecond)
	}
	state := sim.State()

	if math.Abs(state.J1-45) > 1.0 {
		t.Errorf("J1 = %f, want ~45 after SetJoint+multiple Steps", state.J1)
	}
}

func TestSimulatorReset(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	// Move away from home
	sim.SetJoint(0, 90)
	sim.SetJoint(1, 50)
	for i := 0; i < 20; i++ {
		sim.StepWithDT(100 * time.Millisecond)
	}

	// Reset
	sim.Reset()
	for i := 0; i < 20; i++ {
		sim.StepWithDT(100 * time.Millisecond)
	}
	state := sim.State()

	if math.Abs(state.J1) > 1.0 {
		t.Errorf("After reset, J1 = %f, want ~0", state.J1)
	}
	if math.Abs(state.J2-20) > 1.0 {
		t.Errorf("After reset, J2 = %f, want ~20", state.J2)
	}
	if math.Abs(state.J3-7) > 1.0 {
		t.Errorf("After reset, J3 = %f, want ~7", state.J3)
	}
}

func TestSimulatorClamp(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	// Try to set J1 beyond its limit (+90)
	sim.SetJoint(0, 200)
	for i := 0; i < 20; i++ {
		sim.StepWithDT(100 * time.Millisecond)
	}
	state := sim.State()

	if state.J1 > 90 {
		t.Errorf("J1 = %f, should be clamped to 90", state.J1)
	}
}

func TestSimulatorRandomPose(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	sim.RandomPose()
	sim.Step()
	state := sim.State()

	// Joints should be within limits
	joints := robot.AllJoints()
	for i := 0; i < 4; i++ {
		val := state.Joints()[i]
		if val < joints[i].Min || val > joints[i].Max {
			t.Errorf("Joint %d = %f, outside limits [%f, %f]", i, val, joints[i].Min, joints[i].Max)
		}
	}
}

func TestSimulatorForwardKinematics(t *testing.T) {
	s := robot.NewState()
	sim := New(s)

	// Set a known configuration
	sim.SetJoint(0, 0)
	sim.SetJoint(1, 0)
	sim.SetJoint(2, 0)
	sim.SetJoint(3, 0)
	sim.Step()
	state := sim.State()

	// Cartesian should be finite
	if math.IsNaN(state.X) || math.IsNaN(state.Y) || math.IsNaN(state.Z) {
		t.Errorf("Cartesian position contains NaN: X=%f Y=%f Z=%f", state.X, state.Y, state.Z)
	}
	if math.IsInf(state.X, 0) || math.IsInf(state.Y, 0) || math.IsInf(state.Z, 0) {
		t.Errorf("Cartesian position contains Inf: X=%f Y=%f Z=%f", state.X, state.Y, state.Z)
	}
}
