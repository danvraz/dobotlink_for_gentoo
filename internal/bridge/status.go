package bridge

import (
	"encoding/json"
	"net/http"
	"time"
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

func (s *Server) Status() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(status{
			Version: Version, LabVersion: s.config.Version, Ports: s.dev.snapshot(),
			InitializationWrites: s.config.InitializationWrites,
		})
	})
	return mux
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
