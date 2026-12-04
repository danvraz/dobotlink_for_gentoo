// Package mesh loads Collada (.dae) meshes for the Dobot Magician digital twin.
//
// It parses the original CAD assets from:
//   https://github.com/shiv207/dobotlink/tree/main/app/dist/models/magician
//
// The loader extracts vertex positions and triangle indices, then generates
// wireframe edges from the triangle faces. The meshes use Z_UP coordinates
// in meters, matching the robot kinematics.
package mesh

import (
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"dobotlink-linux/internal/renderer"
)

// COLLADA is the root element of a Collada document.
type COLLADA struct {
	XMLName             xml.Name `xml:"COLLADA"`
	Asset               Asset               `xml:"asset"`
	LibraryGeometries   LibraryGeometries   `xml:"library_geometries"`
	LibraryVisualScenes LibraryVisualScenes `xml:"library_visual_scenes"`
}

// Asset contains asset metadata.
type Asset struct {
	Unit    Unit    `xml:"unit"`
	UpAxis  UpAxis  `xml:"up_axis"`
}

// Unit describes the unit of measurement.
type Unit struct {
	Name  string `xml:"name,attr"`
	Meter string `xml:"meter,attr"`
}

// UpAxis describes the up axis.
type UpAxis struct {
	Data string `xml:",chardata"`
}

// LibraryGeometries contains geometry definitions.
type LibraryGeometries struct {
	Geometries []Geometry `xml:"geometry"`
}

// Geometry contains a mesh.
type Geometry struct {
	ID   string `xml:"id,attr"`
	Name string `xml:"name,attr"`
	Mesh rendererMesh `xml:"mesh"`
}

// rendererMesh is a local alias to avoid conflict with renderer.Mesh.
type rendererMesh struct {
	Sources    []Source    `xml:"source"`
	Vertices   []Vertices  `xml:"vertices"`
	Triangles  []Triangles `xml:"triangles"`
	Polylist   []Polylist  `xml:"polylist"`
}

// Source contains a float array of data.
type Source struct {
	ID   string `xml:"id,attr"`
	FloatArray FloatArray `xml:"float_array"`
	TechniqueCommon TechniqueCommon `xml:"technique_common"`
}

// FloatArray contains raw float data.
type FloatArray struct {
	ID    string `xml:"id,attr"`
	Count int    `xml:"count,attr"`
	Data  string `xml:",chardata"`
}

// TechniqueCommon describes the data layout.
type TechniqueCommon struct {
	Accessor Accessor `xml:"accessor"`
}

// Accessor describes how to read the source data.
type Accessor struct {
	Count   int    `xml:"count,attr"`
	Stride  int    `xml:"stride,attr"`
	Params  []Param `xml:"param"`
}

// Param describes a single component.
type Param struct {
	Name string `xml:"name,attr"`
	Type string `xml:"type,attr"`
}

// Vertices references a position source.
type Vertices struct {
	ID     string `xml:"id,attr"`
	Input  []Input `xml:"input"`
}

// Triangles contains triangle face data.
type Triangles struct {
	Input    []Input `xml:"input"`
	P        string  `xml:"p"`
	Count    int     `xml:"count,attr"`
}

// Polylist contains polygon face data.
type Polylist struct {
	Input    []Input `xml:"input"`
	P        string  `xml:"p"`
	Count    int     `xml:"count,attr"`
}

// Input references a source with a semantic and offset.
type Input struct {
	Semantic string `xml:"semantic,attr"`
	Source   string `xml:"source,attr"`
	Offset   int    `xml:"offset,attr"`
}

// LibraryVisualScenes contains the scene hierarchy.
type LibraryVisualScenes struct {
	VisualScenes []VisualScene `xml:"visual_scene"`
}

// VisualScene contains nodes.
type VisualScene struct {
	Nodes []Node `xml:"node"`
}

// Node is a scene graph node with transforms and geometry instances.
type Node struct {
	Name   string   `xml:"name,attr"`
	ID     string   `xml:"id,attr"`
	Matrix []Matrix `xml:"matrix"`
	InstanceGeometry []InstanceGeometry `xml:"instance_geometry"`
}

// Matrix is a 4x4 transform matrix.
type Matrix struct {
	Data string `xml:",chardata"`
}

// InstanceGeometry references a geometry.
type InstanceGeometry struct {
	URL string `xml:"url,attr"`
}

// LoadMesh loads a Collada file and returns a renderer.Mesh with wireframe edges.
func LoadMesh(r io.Reader) (*renderer.Mesh, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read collada: %w", err)
	}

	var doc COLLADA
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse collada: %w", err)
	}

	if doc.Asset.Unit.Meter == "" {
		return nil, fmt.Errorf("no unit specified in collada")
	}
	if doc.Asset.UpAxis.Data != "Z_UP" {
		return nil, fmt.Errorf("expected Z_UP axis, got %s", doc.Asset.UpAxis.Data)
	}

	// Build source lookup: source ID -> float data
	sources := make(map[string][]float64)
	for _, geom := range doc.LibraryGeometries.Geometries {
		for _, src := range geom.Mesh.Sources {
			values := parseFloats(src.FloatArray.Data)
			sources[src.ID] = values
		}
	}

	// Collect all vertices and triangles
	var allVertices []renderer.Vec3
	var allTriangles [][3]int

	vertexOffset := 0
	for _, geom := range doc.LibraryGeometries.Geometries {
		verts, tris, err := extractGeometry(geom.Mesh, sources)
		if err != nil {
			return nil, fmt.Errorf("extract geometry %s: %w", geom.ID, err)
		}
		// Offset triangle indices
		for i := range tris {
			tris[i][0] += vertexOffset
			tris[i][1] += vertexOffset
			tris[i][2] += vertexOffset
		}
		allVertices = append(allVertices, verts...)
		allTriangles = append(allTriangles, tris...)
		vertexOffset += len(verts)
	}

	if len(allVertices) == 0 {
		return nil, fmt.Errorf("no vertices found in collada")
	}

	// Build wireframe edges from triangles (deduplicated)
	edges := triangleEdges(allTriangles)

	return &renderer.Mesh{
		Vertices: allVertices,
		Edges:    edges,
		Name:     "collada-mesh",
	}, nil
}

// extractGeometry extracts vertices and triangles from a mesh.
func extractGeometry(m rendererMesh, sources map[string][]float64) ([]renderer.Vec3, [][3]int, error) {
	// Find the position source
	posSource := ""
	for _, v := range m.Vertices {
		for _, inp := range v.Input {
			if inp.Semantic == "POSITION" {
				posSource = strings.TrimPrefix(inp.Source, "#")
			}
		}
	}

	if posSource == "" {
		return nil, nil, fmt.Errorf("no position source found")
	}

	positions, ok := sources[posSource]
	if !ok {
		return nil, nil, fmt.Errorf("position source %s not found", posSource)
	}

	// Build vertices from positions (stride 3: X, Y, Z)
	var vertices []renderer.Vec3
	for i := 0; i+2 < len(positions); i += 3 {
		vertices = append(vertices, renderer.Vec3{X: positions[i], Y: positions[i+1], Z: positions[i+2]})
	}

	// Collect triangles
	var triangles [][3]int
	for _, tri := range m.Triangles {
		tris, err := parseTriangles(tri.P, tri.Input, len(tri.Input))
		if err != nil {
			return nil, nil, err
		}
		triangles = append(triangles, tris...)
	}
	for _, poly := range m.Polylist {
		tris, err := parseTriangles(poly.P, poly.Input, len(poly.Input))
		if err != nil {
			return nil, nil, err
		}
		triangles = append(triangles, tris...)
	}

	return vertices, triangles, nil
}

// parseTriangles parses the p (index) data for triangles.
func parseTriangles(pData string, inputs []Input, stride int) ([][3]int, error) {
	fields := strings.Fields(pData)
	if len(fields) == 0 {
		return nil, nil
	}

	var indices []int
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, err
		}
		indices = append(indices, n)
	}

	// Position is the first input with semantic POSITION (offset 0 usually)
	posOffset := -1
	for i, inp := range inputs {
		if inp.Semantic == "POSITION" {
			posOffset = i
			break
		}
	}
	if posOffset < 0 {
		posOffset = 0
	}

	var triangles [][3]int
	numVertices := len(indices) / stride
	for i := 0; i+2 < numVertices; i++ {
		v0 := indices[i*stride+posOffset]
		v1 := indices[(i+1)*stride+posOffset]
		v2 := indices[(i+2)*stride+posOffset]
		triangles = append(triangles, [3]int{v0, v1, v2})
	}
	return triangles, nil
}

// triangleEdges builds a deduplicated edge list from triangles.
func triangleEdges(tris [][3]int) [][2]int {
	edgeSet := make(map[[2]int]bool)
	for _, t := range tris {
		edges := [][2]int{
			{t[0], t[1]},
			{t[1], t[2]},
			{t[2], t[0]},
		}
		for _, e := range edges {
			a, b := e[0], e[1]
			if a > b {
				a, b = b, a
			}
			edgeSet[[2]int{a, b}] = true
		}
	}
	edges := make([][2]int, 0, len(edgeSet))
	for e := range edgeSet {
		edges = append(edges, e)
	}
	return edges
}

// parseFloats parses a whitespace-separated list of floats.
func parseFloats(s string) []float64 {
	fields := strings.Fields(s)
	values := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err == nil {
			values = append(values, v)
		}
	}
	return values
}
