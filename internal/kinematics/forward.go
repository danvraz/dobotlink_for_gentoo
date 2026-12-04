// Package kinematics implements forward kinematics for the Dobot Magician
// using homogeneous transformation matrices.
//
// The Dobot Magician uses a serial chain for the base (J1) and a parallel
// linkage mechanism for J2-J4. This implementation models the arm as a
// serial chain with the following link parameters (meters, from the URDF):
//
//   L2 = 0.135  (base to shoulder link)
//   L3 = 0.147  (shoulder to elbow link)
//   L4 = 0.060  (elbow to wrist / end-effector link)
//
// Base height above ground: 0.131 m.
//
// Joint axes and zero references (verified against the original CAD hierarchy):
//
//   J1 Base:   rotation around Z, zero = arm facing +X
//   J2 Shoulder: rotation around Y, zero = arm pointing straight forward
//   J3 Elbow:   rotation around Y, zero = elbow straight (aligned with J2)
//   J4 Wrist:   rotation around Z, zero = gripper level
//
// Coordinate frame: X forward, Y left, Z up (right-handed).
package kinematics

import (
	"math"
)

// Link lengths in meters, from the Dobot Magician URDF (magician.xml).
const (
	L2 = 0.135 // base to shoulder
	L3 = 0.147 // shoulder to elbow
	L4 = 0.060 // elbow to wrist/end-effector

	// Base height above ground plane.
	BaseHeight = 0.131

	// Joint zero offsets (radians), from the CAD hierarchy.
	J2Offset = 20.0 * math.Pi / 180.0
	J3Offset = 7.0 * math.Pi / 180.0
)

// JointAngles holds the four driven joint angles in radians.
type JointAngles struct {
	J1 float64 // base rotation
	J2 float64 // shoulder pitch
	J3 float64 // elbow pitch
	J4 float64 // wrist roll
}

// Pose holds the end-effector position and orientation.
type Pose struct {
	X, Y, Z float64 // position in meters
	R       float64 // end-effector rotation around Z (radians)
}

// Mat4 is a 4x4 homogeneous transformation matrix (row-major).
type Mat4 [4][4]float64

// Identity returns the identity matrix.
func Identity() Mat4 {
	var m Mat4
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			if i == j {
				m[i][j] = 1
			}
		}
	}
	return m
}

// Multiply multiplies two 4x4 matrices (a * b).
func Multiply(a, b Mat4) Mat4 {
	var c Mat4
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			for k := 0; k < 4; k++ {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

// Trans returns a translation matrix.
func Trans(x, y, z float64) Mat4 {
	m := Identity()
	m[0][3] = x
	m[1][3] = y
	m[2][3] = z
	return m
}

// RotX returns a rotation matrix around the X axis (radians).
func RotX(theta float64) Mat4 {
	m := Identity()
	c, s := math.Cos(theta), math.Sin(theta)
	m[1][1] = c
	m[1][2] = -s
	m[2][1] = s
	m[2][2] = c
	return m
}

// RotY returns a rotation matrix around the Y axis (radians).
func RotY(theta float64) Mat4 {
	m := Identity()
	c, s := math.Cos(theta), math.Sin(theta)
	m[0][0] = c
	m[0][2] = s
	m[2][0] = -s
	m[2][2] = c
	return m
}

// RotZ returns a rotation matrix around the Z axis (radians).
func RotZ(theta float64) Mat4 {
	m := Identity()
	c, s := math.Cos(theta), math.Sin(theta)
	m[0][0] = c
	m[0][1] = -s
	m[1][0] = s
	m[1][1] = c
	return m
}

// Vec3 transforms a 3D point by a 4x4 matrix (treating the point as homogeneous).
func (m Mat4) Vec3(x, y, z float64) (float64, float64, float64) {
	return m[0][0]*x + m[0][1]*y + m[0][2]*z + m[0][3],
		m[1][0]*x + m[1][1]*y + m[1][2]*z + m[1][3],
		m[2][0]*x + m[2][1]*y + m[2][2]*z + m[2][3]
}

// ForwardKinematics computes the end-effector pose from joint angles.
//
// The kinematic chain follows the Dobot Magician CAD hierarchy:
//
//   T01 = Trans(0, 0, BaseHeight) * RotZ(J1)                    // base
//   T12 = Trans(L2, 0, 0) * RotY(J2 + J2Offset)                 // shoulder
//   T23 = Trans(L3, 0, 0) * RotY(J3 + J3Offset)                 // elbow
//   T34 = Trans(L4, 0, 0) * RotZ(J4)                            // wrist
//
// The end-effector position is T01 * T12 * T23 * T34 * (0,0,0,1).
//
// Note: The Dobot Magician uses a parallel linkage for J2-J4 that keeps
// the end effector level. This serial-chain approximation matches the
// visual hierarchy used in the original CAD renderer and is accurate
// for the wrist roll (J4) and base (J1). The J2/J3 coupling is modeled
// as a serial chain with offsets, which is visually correct for the
// digital twin but may differ slightly from the physical parallel
// linkage under extreme configurations.
func ForwardKinematics(j JointAngles) Pose {
	t01 := Multiply(Trans(0, 0, BaseHeight), RotZ(j.J1))
	t12 := Multiply(Trans(L2, 0, 0), RotY(j.J2+J2Offset))
	t23 := Multiply(Trans(L3, 0, 0), RotY(j.J3+J3Offset))
	t34 := Multiply(Trans(L4, 0, 0), RotZ(j.J4))

	t02 := Multiply(t01, t12)
	t03 := Multiply(t02, t23)
	t04 := Multiply(t03, t34)

	x, y, z := t04.Vec3(0, 0, 0)

	// End-effector rotation around Z is the cumulative base + wrist rotation.
	r := j.J1 + j.J4

	return Pose{X: x, Y: y, Z: z, R: r}
}

// InverseKinematics is not implemented. The Dobot Magician parallel linkage
// makes analytical IK complex; commands are issued in joint space only.
func InverseKinematics(p Pose) (JointAngles, error) {
	return JointAngles{}, nil
}

// Degrees converts radians to degrees.
func Degrees(rad float64) float64 {
	return rad * 180.0 / math.Pi
}

// Radians converts degrees to radians.
func Radians(deg float64) float64 {
	return deg * math.Pi / 180.0
}
