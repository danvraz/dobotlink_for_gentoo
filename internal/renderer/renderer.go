// Package renderer implements a terminal-based 3D rendering engine for the
// Dobot Magician digital twin.
//
// It provides:
//   - 3D vector/matrix math
//   - Perspective camera with orbit, zoom, pan, and preset views
//   - Mesh loading and scene graph (kinematic hierarchy)
//   - ANSI/Unicode wireframe rendering with z-buffer
//   - Graceful fallback to pure text rendering
//
// The renderer is independent of Bubble Tea and can be tested standalone.
package renderer

import (
	"math"
	"strings"
)

// Vec3 is a 3D vector.
type Vec3 struct {
	X, Y, Z float64
}

// Add adds two vectors.
func (v Vec3) Add(o Vec3) Vec3 { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }

// Sub subtracts two vectors.
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }

// Mul multiplies a vector by a scalar.
func (v Vec3) Mul(s float64) Vec3 { return Vec3{v.X * s, v.Y * s, v.Z * s} }

// Dot returns the dot product.
func (v Vec3) Dot(o Vec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }

// Cross returns the cross product.
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

// Norm returns the vector magnitude.
func (v Vec3) Norm() float64 { return math.Sqrt(v.Dot(v)) }

// Normalize returns the unit vector.
func (v Vec3) Normalize() Vec3 {
	n := v.Norm()
	if n == 0 {
		return Vec3{}
	}
	return v.Mul(1 / n)
}

// Mat4 is a 4x4 matrix (row-major).
type Mat4 [4][4]float64

// Identity returns the identity matrix.
func Ident() Mat4 {
	var m Mat4
	for i := 0; i < 4; i++ {
		m[i][i] = 1
	}
	return m
}

// Mul multiplies two matrices.
func (m Mat4) Mul(o Mat4) Mat4 {
	var r Mat4
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			for k := 0; k < 4; k++ {
				r[i][j] += m[i][k] * o[k][j]
			}
		}
	}
	return r
}

// Vec3 transforms a point by the matrix.
func (m Mat4) Vec3(v Vec3) Vec3 {
	return Vec3{
		m[0][0]*v.X + m[0][1]*v.Y + m[0][2]*v.Z + m[0][3],
		m[1][0]*v.X + m[1][1]*v.Y + m[1][2]*v.Z + m[1][3],
		m[2][0]*v.X + m[2][1]*v.Y + m[2][2]*v.Z + m[2][3],
	}
}

// Trans returns a translation matrix.
func Trans(x, y, z float64) Mat4 {
	m := Ident()
	m[0][3] = x
	m[1][3] = y
	m[2][3] = z
	return m
}

// RotX returns rotation around X axis (radians).
func RotX(theta float64) Mat4 {
	m := Ident()
	c, s := math.Cos(theta), math.Sin(theta)
	m[1][1] = c
	m[1][2] = -s
	m[2][1] = s
	m[2][2] = c
	return m
}

// RotY returns rotation around Y axis (radians).
func RotY(theta float64) Mat4 {
	m := Ident()
	c, s := math.Cos(theta), math.Sin(theta)
	m[0][0] = c
	m[0][2] = s
	m[2][0] = -s
	m[2][2] = c
	return m
}

// RotZ returns rotation around Z axis (radians).
func RotZ(theta float64) Mat4 {
	m := Ident()
	c, s := math.Cos(theta), math.Sin(theta)
	m[0][0] = c
	m[0][1] = -s
	m[1][0] = s
	m[1][1] = c
	return m
}

// Perspective returns a perspective projection matrix.
func Perspective(fov, aspect, near, far float64) Mat4 {
	f := 1.0 / math.Tan(fov/2)
	m := Mat4{}
	m[0][0] = f / aspect
	m[1][1] = f
	m[2][2] = (far + near) / (near - far)
	m[2][3] = (2 * far * near) / (near - far)
	m[3][2] = -1
	return m
}

// Mesh is a 3D mesh with vertices and edges (wireframe).
type Mesh struct {
	Vertices []Vec3
	Edges    [][2]int // pairs of vertex indices
	Name     string
}

// Edge returns the two endpoints of an edge.
func EdgeEndpoints(e [2]int) (int, int) { return e[0], e[1] }

// ProjectedPoint is a 3D point projected to 2D screen space.
type ProjectedPoint struct {
	X, Y   int    // screen coordinates
	Z      float64 // depth (for z-buffer)
	Valid  bool   // true if within screen bounds
}

// Camera is a perspective camera with orbit controls.
type Camera struct {
	Position Vec3
	Target   Vec3
	Up       Vec3

	// Orbit parameters
	Distance float64
	Yaw      float64 // radians, rotation around Y
	Pitch    float64 // radians, rotation around X

	// Projection
	FOV     float64 // radians
	Near    float64
	Far     float64
	Aspect  float64
}

// NewCamera creates a camera with default orbit settings.
func NewCamera(width, height int) *Camera {
	return &Camera{
		Position: Vec3{0, -40, 30},
		Target:   Vec3{0, 0, 10},
		Up:       Vec3{0, 0, 1},
		Distance: 40,
		Yaw:      0,
		Pitch:    -0.4,
		FOV:      60.0 * math.Pi / 180.0,
		Near:     0.1,
		Far:      100.0,
		Aspect:   float64(width) / float64(height),
	}
}

// Orbit rotates the camera around the target.
func (c *Camera) Orbit(dYaw, dPitch float64) {
	c.Yaw += dYaw
	c.Pitch += dPitch
	// Clamp pitch to avoid flipping
	maxPitch := 1.5
	if c.Pitch > maxPitch {
		c.Pitch = maxPitch
	}
	if c.Pitch < -maxPitch {
		c.Pitch = -maxPitch
	}
	c.updatePosition()
}

// Zoom moves the camera closer or further.
func (c *Camera) Zoom(delta float64) {
	c.Distance += delta
	if c.Distance < 5 {
		c.Distance = 5
	}
	if c.Distance > 200 {
		c.Distance = 200
	}
	c.updatePosition()
}

// Pan moves the camera target.
func (c *Camera) Pan(dx, dy float64) {
	right := c.Up.Cross(c.Target.Sub(c.Position)).Normalize()
	up := c.Up
	c.Target = c.Target.Add(right.Mul(dx)).Add(up.Mul(dy))
	c.updatePosition()
}

func (c *Camera) updatePosition() {
	c.Position = Vec3{
		c.Target.X + c.Distance*math.Cos(c.Pitch)*math.Sin(c.Yaw),
		c.Target.Y - c.Distance*math.Cos(c.Pitch)*math.Cos(c.Yaw),
		c.Target.Z + c.Distance*math.Sin(c.Pitch),
	}
}

// ResetCamera resets to a default isometric view.
func (c *Camera) ResetCamera() {
	c.Distance = 40
	c.Yaw = 0
	c.Pitch = -0.4
	c.Target = Vec3{0, 0, 10}
	c.updatePosition()
}

// ViewMatrix returns the camera view matrix.
func (c *Camera) ViewMatrix() Mat4 {
	forward := c.Target.Sub(c.Position).Normalize()
	right := forward.Cross(c.Up).Normalize()
	up := right.Cross(forward)

	m := Ident()
	m[0][0] = right.X
	m[0][1] = right.Y
	m[0][2] = right.Z
	m[1][0] = up.X
	m[1][1] = up.Y
	m[1][2] = up.Z
	m[2][0] = -forward.X
	m[2][1] = -forward.Y
	m[2][2] = -forward.Z
	m[0][3] = -right.Dot(c.Position)
	m[1][3] = -up.Dot(c.Position)
	m[2][3] = forward.Dot(c.Position)
	return m
}

// ProjectionMatrix returns the projection matrix.
func (c *Camera) ProjectionMatrix() Mat4 {
	return Perspective(c.FOV, c.Aspect, c.Near, c.Far)
}

// SetAspect updates the camera aspect ratio.
func (c *Camera) SetAspect(width, height int) {
	if height == 0 {
		height = 1
	}
	c.Aspect = float64(width) / float64(height)
}

// PresetView sets the camera to a standard engineering view.
func (c *Camera) PresetView(view string) {
	c.Target = Vec3{0, 0, 10}
	switch view {
	case "iso":
		c.Distance = 40
		c.Yaw = 0.7
		c.Pitch = -0.4
	case "front":
		c.Distance = 50
		c.Yaw = 0
		c.Pitch = 0
	case "side":
		c.Distance = 50
		c.Yaw = math.Pi / 2
		c.Pitch = 0
	case "top":
		c.Distance = 50
		c.Yaw = 0
		c.Pitch = -math.Pi / 2
	}
	c.updatePosition()
}

// Scene holds the rendered scene: meshes with their transforms.
type Scene struct {
	Meshes []MeshEntry
}

// MeshEntry is a mesh with a model transform.
type MeshEntry struct {
	Mesh    *Mesh
	Transform Mat4
	Visible bool
}

// NewScene creates an empty scene.
func NewScene() *Scene {
	return &Scene{}
}

// AddMesh adds a mesh to the scene.
func (s *Scene) AddMesh(mesh *Mesh, transform Mat4) {
	s.Meshes = append(s.Meshes, MeshEntry{Mesh: mesh, Transform: transform, Visible: true})
}

// Project projects a 3D point through the view and projection matrices to screen space.
func Project(p Vec3, view, proj Mat4, width, height int) ProjectedPoint {
	// View transform
	v := view.Vec3(p)
	// Perspective divide (simplified: use z directly for depth)
	z := v.Z

	// Simple perspective projection to screen
	// Convert meters to screen units with a scale factor
	scale := float64(width) / 2.0 / 50.0 // 50 units = half screen width
	sx := v.X * scale
	sy := -v.Y * scale // flip Y (screen Y is down)

	px := int(float64(width)/2 + sx)
	py := int(float64(height)/2 + sy)

	valid := px >= 0 && px < width && py >= 0 && py < height && z > 0.1

	return ProjectedPoint{X: px, Y: py, Z: z, Valid: valid}
}

// Renderer renders a scene to a terminal frame buffer.
type Renderer struct {
	width  int
	height int
	buffer [][]rune
	zBuf   [][]float64
}

// NewRenderer creates a renderer for the given terminal size.
func NewRenderer(width, height int) *Renderer {
	r := &Renderer{
		width:  width,
		height: height,
	}
	r.Resize(width, height)
	return r
}

// Resize updates the renderer dimensions.
func (r *Renderer) Resize(width, height int) {
	r.width = width
	r.height = height
	r.buffer = make([][]rune, height)
	r.zBuf = make([][]float64, height)
	for i := 0; i < height; i++ {
		r.buffer[i] = make([]rune, width)
		r.zBuf[i] = make([]float64, width)
		for j := 0; j < width; j++ {
			r.buffer[i][j] = ' '
			r.zBuf[i][j] = 1e9
		}
	}
}

// Clear clears the frame buffer.
func (r *Renderer) Clear() {
	if r.height == 0 || r.width == 0 {
		return
	}
	for i := 0; i < r.height; i++ {
		if r.buffer[i] == nil {
			r.buffer[i] = make([]rune, r.width)
			r.zBuf[i] = make([]float64, r.width)
		}
		for j := 0; j < r.width; j++ {
			r.buffer[i][j] = ' '
			r.zBuf[i][j] = 1e9
		}
	}
}

// DrawPoint draws a point with depth testing.
func (r *Renderer) DrawPoint(x, y int, z float64, ch rune) {
	if r.height == 0 || r.width == 0 {
		return
	}
	if x < 0 || x >= r.width || y < 0 || y >= r.height {
		return
	}
	if z < r.zBuf[y][x] {
		r.zBuf[y][x] = z
		r.buffer[y][x] = ch
	}
}

// DrawLine draws a line from (x0,y0,z0) to (x1,y1,z1) with depth testing.
// Uses Bresenham's algorithm with z-interpolation.
func (r *Renderer) DrawLine(x0, y0 int, z0 float64, x1, y1 int, z1 float64, ch rune) {
	dx := abs(x1 - x0)
	dy := abs(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy

	for {
		// Interpolate z
		t := 0.0
		if dx > dy {
			t = float64(x0-x0) / float64(dx) // placeholder
			if dx > 0 {
				t = float64(abs(x0-x1)) / float64(dx)
			}
		} else if dy > 0 {
			t = float64(abs(y0-y1)) / float64(dy)
		}
		z := z0 + (z1-z0)*t
		r.DrawPoint(x0, y0, z, ch)

		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Render draws the scene into the frame buffer.
func (r *Renderer) Render(scene *Scene, cam *Camera) {
	if r.height == 0 || r.width == 0 {
		return
	}
	r.Clear()

	view := cam.ViewMatrix()
	proj := cam.ProjectionMatrix()

	for _, entry := range scene.Meshes {
		if !entry.Visible {
			continue
		}
		mesh := entry.Mesh
		model := entry.Transform

		// Project all vertices
		points := make([]ProjectedPoint, len(mesh.Vertices))
		for i, v := range mesh.Vertices {
			// Apply model transform
			wv := model.Vec3(v)
			// Apply view transform
			viewV := view.Vec3(wv)
			points[i] = Project(viewV, view, proj, r.width, r.height)
		}

		// Draw edges
		for _, edge := range mesh.Edges {
			a, b := edge[0], edge[1]
			pa, pb := points[a], points[b]
			if pa.Valid && pb.Valid {
				r.DrawLine(pa.X, pa.Y, pa.Z, pb.X, pb.Y, pb.Z, '·')
			}
		}

		// Draw vertices
		for _, p := range points {
			if p.Valid {
				r.DrawPoint(p.X, p.Y, p.Z, '·')
			}
		}
	}
}

// String returns the frame buffer as a string with ANSI borders.
func (r *Renderer) String() string {
	var b strings.Builder
	for y := 0; y < r.height; y++ {
		for x := 0; x < r.width; x++ {
			ch := r.buffer[y][x]
			if ch == ' ' {
				b.WriteRune(' ')
			} else {
				b.WriteRune(ch)
			}
		}
		b.WriteRune('\n')
	}
	return b.String()
}
