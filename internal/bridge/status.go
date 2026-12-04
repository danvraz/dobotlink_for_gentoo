package bridge

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"dobotlink-linux/internal/protocol2"
)

type portStatus struct {
	PortInfo
	Model     string     `json:"model,omitempty"`
	Pose      *Pose      `json:"pose,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

type status struct {
	Version              string       `json:"version"`
	LabVersion           string       `json:"labVersion"`
	Ports                []portStatus `json:"ports"`
	InitializationWrites bool         `json:"initializationWrites"`
}

type commandRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// moveJointParams describes a Dobot Protocol 2 SetPTPCmd (ID 84) in absolute
// joint-angle mode (mode 2): x=J1, y=J2, z=J3, r=J4 in degrees.
type moveJointParams struct {
	PortName string  `json:"portName"`
	Mode     byte    `json:"mode"`
	J1       float64 `json:"j1"`
	J2       float64 `json:"j2"`
	J3       float64 `json:"j3"`
	J4       float64 `json:"j4"`
}

// Control serves the private Unix control socket: GET /status for telemetry and
// POST /command to issue device commands. Motion commands require
// --initialization-writes.
func (s *Server) Control() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(status{
			Version: Version, LabVersion: s.config.Version, Ports: s.dev.snapshot(),
			InitializationWrites: s.config.InitializationWrites,
		})
	})
	mux.HandleFunc("POST /command", func(w http.ResponseWriter, r *http.Request) {
		var call commandRequest
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil || call.Method == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid command request"})
			return
		}
		result, err := s.moveToJoint(r.Context(), call.Params)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Message})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	})
	return mux
}

// moveToJoint sends a SetPTPCmd (ID 84) in absolute joint-angle mode to the named
// connected device. Requires --initialization-writes.
func (s *Server) moveToJoint(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	if !s.config.InitializationWrites {
		return nil, &rpcError{-32604, "Initialization writes are disabled."}
	}
	var p moveJointParams
	if json.Unmarshal(raw, &p) != nil || p.PortName == "" || p.Mode > 2 {
		return nil, invalidParams
	}
	s.dev.mu.Lock()
	var con *connection
	var path string
	for pth, c := range s.dev.open {
		if pth == p.PortName || strings.HasSuffix(pth, "/"+p.PortName) {
			con = c
			path = pth
			break
		}
	}
	if con == nil {
		s.dev.mu.Unlock()
		return nil, invalidDevice
	}
	s.dev.mu.Unlock()

	var buf bytes.Buffer
	buf.WriteByte(p.Mode)
	if err := binary.Write(&buf, binary.LittleEndian, float32(p.J1)); err != nil {
		return nil, invalidParams
	}
	if err := binary.Write(&buf, binary.LittleEndian, float32(p.J2)); err != nil {
		return nil, invalidParams
	}
	if err := binary.Write(&buf, binary.LittleEndian, float32(p.J3)); err != nil {
		return nil, invalidParams
	}
	if err := binary.Write(&buf, binary.LittleEndian, float32(p.J4)); err != nil {
		return nil, invalidParams
	}

	if _, err := s.call(ctx, path, con, protocol2.Packet{ID: 84, Control: 1, Params: buf.Bytes()}); err != nil {
		return nil, serialError(err)
	}
	return true, nil
}

func (d *devices) snapshot() []portStatus {
	ports := d.candidates()
	result := make([]portStatus, 0, len(ports))
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reapLocked()
	for _, port := range ports {
		entry := portStatus{PortInfo: port.PortInfo}
		entry.Status = "unconnected"
		if con := d.open[port.path]; con != nil {
			entry.Model, entry.Pose, entry.Status = con.model, con.pose, "connected"
			if con.pose != nil {
				at := con.updatedAt
				entry.UpdatedAt = &at
			}
		}
		result = append(result, entry)
	}
	return result
}
