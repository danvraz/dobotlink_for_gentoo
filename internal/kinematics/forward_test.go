package kinematics

import (
	"math"
	"testing"
)

// TestForwardKinematicsConsistency verifies that small angle changes produce
// small, continuous position changes (no discontinuities).
func TestForwardKinematicsConsistency(t *testing.T) {
	j := JointAngles{J1: 0, J2: 0, J3: 0, J4: 0}
	p0 := ForwardKinematics(j)

	// Small angle changes should produce small position changes
	j2 := JointAngles{J1: 0.001, J2: 0, J3: 0, J4: 0}
	p2 := ForwardKinematics(j2)

	dx := math.Abs(p2.X - p0.X)
	dy := math.Abs(p2.Y - p0.Y)
	dz := math.Abs(p2.Z - p0.Z)

	if dx > 0.1 || dy > 0.1 || dz > 0.1 {
		t.Errorf("Tiny angle change caused large position change: dx=%f dy=%f dz=%f", dx, dy, dz)
	}

	// Larger change should produce proportionally larger change
	j45 := JointAngles{J1: math.Pi / 4, J2: 0, J3: 0, J4: 0}
	p45 := ForwardKinematics(j45)
	dx45 := math.Abs(p45.X - p0.X)
	dy45 := math.Abs(p45.Y - p0.Y)
	if dx45 < 0.01 && dy45 < 0.01 {
		t.Errorf("45deg J1 rotation produced negligible position change: dx=%f dy=%f", dx45, dy45)
	}
}

// TestForwardKinematicsJ1Rotation verifies base rotation moves the arm in XY plane.
func TestForwardKinematicsJ1Rotation(t *testing.T) {
	j0 := JointAngles{J1: 0, J2: 0, J3: 0, J4: 0}
	p0 := ForwardKinematics(j0)

	j90 := JointAngles{J1: math.Pi / 2, J2: 0, J3: 0, J4: 0}
	p90 := ForwardKinematics(j90)

	// Rotating 90 degrees should significantly change X and Y
	xy0 := math.Sqrt(p0.X*p0.X + p0.Y*p0.Y)
	xy90 := math.Sqrt(p90.X*p90.X + p90.Y*p90.Y)

	// Radial distance should be preserved (rotation doesn't change reach)
	if math.Abs(xy90-xy0) > 0.01 {
		t.Errorf("J1 rotation changed radial reach: %f vs %f", xy90, xy0)
	}
}

// TestForwardKinematicsJ4Rotation verifies wrist rotation doesn't change position.
func TestForwardKinematicsJ4Rotation(t *testing.T) {
	j0 := JointAngles{J1: 0, J2: 0, J3: 0, J4: 0}
	p0 := ForwardKinematics(j0)

	j90 := JointAngles{J1: 0, J2: 0, J3: 0, J4: math.Pi / 2}
	p90 := ForwardKinematics(j90)

	// J4 rotation around Z at the end-effector shouldn't change position
	if math.Abs(p90.X-p0.X) > 0.01 || math.Abs(p90.Y-p0.Y) > 0.01 || math.Abs(p90.Z-p0.Z) > 0.01 {
		t.Errorf("J4 rotation changed position: %+v vs %+v", p90, p0)
	}
}

// TestForwardKinematicsJ2LiftsArm verifies shoulder pitch changes Z height.
func TestForwardKinematicsJ2LiftsArm(t *testing.T) {
	j0 := JointAngles{J1: 0, J2: 0, J3: 0, J4: 0}
	p0 := ForwardKinematics(j0)

	jUp := JointAngles{J1: 0, J2: math.Pi / 4, J3: 0, J4: 0}
	pUp := ForwardKinematics(jUp)

	// Positive shoulder pitch should generally increase Z (lift the arm)
	// (may not always due to joint offsets, but should produce a change)
	if math.Abs(pUp.Z-p0.Z) < 0.001 {
		t.Errorf("J2 pitch change produced no Z change: %f vs %f", pUp.Z, p0.Z)
	}
}

// TestDegreesRadians verifies conversion functions.
func TestDegreesRadians(t *testing.T) {
	if math.Abs(Degrees(math.Pi)-180) > 0.001 {
		t.Errorf("Degrees(Pi) = %f, want 180", Degrees(math.Pi))
	}
	if math.Abs(Radians(180)-math.Pi) > 0.001 {
		t.Errorf("Radians(180) = %f, want Pi", Radians(180))
	}
}

// TestClampAngle verifies joint limits.
func TestClampAngle(t *testing.T) {
	if ClampAngle("J1 Base", 100) != 90 {
		t.Errorf("ClampAngle(J1, 100) = %f, want 90", ClampAngle("J1 Base", 100))
	}
	if ClampAngle("J1 Base", -100) != -90 {
		t.Errorf("ClampAngle(J1, -100) = %f, want -90", ClampAngle("J1 Base", -100))
	}
	if ClampAngle("J1 Base", 45) != 45 {
		t.Errorf("ClampAngle(J1, 45) = %f, want 45", ClampAngle("J1 Base", 45))
	}
}

// TestChainLinks verifies the kinematic chain has the expected links.
func TestChainLinks(t *testing.T) {
	if len(Chain.Links) != 4 {
		t.Errorf("Chain has %d links, want 4", len(Chain.Links))
	}
	if Chain.BaseHeight != BaseHeight {
		t.Errorf("Chain.BaseHeight = %f, want %f", Chain.BaseHeight, BaseHeight)
	}
	if Chain.Links[0].Name != "J1 Base" {
		t.Errorf("Link 0 name = %s, want J1 Base", Chain.Links[0].Name)
	}
}

// TestReachLimit verifies the end effector stays within max reach.
func TestReachLimit(t *testing.T) {
	maxReach := BaseHeight + L2 + L3 + L4
	testConfigs := []JointAngles{
		{0, 0, 0, 0},
		{math.Pi / 2, 0, 0, 0},
		{0, math.Pi / 2, 0, 0},
		{0, 0, math.Pi / 2, 0},
		{math.Pi / 4, math.Pi / 4, math.Pi / 4, math.Pi / 4},
	}
	for _, j := range testConfigs {
		p := ForwardKinematics(j)
		reach := math.Sqrt(p.X*p.X + p.Y*p.Y + (p.Z-BaseHeight)*(p.Z-BaseHeight))
		if reach > maxReach+0.01 {
			t.Errorf("Reach %f exceeds max %f for config %+v", reach, maxReach, j)
		}
	}
}
