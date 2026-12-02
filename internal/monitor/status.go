package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

type Status struct {
	Version              string `json:"version"`
	LabVersion           string `json:"labVersion"`
	Ports                []Port `json:"ports"`
	InitializationWrites bool   `json:"initializationWrites"`
}

type Port struct {
	Name        string     `json:"portName"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Model       string     `json:"model,omitempty"`
	Pose        *Pose      `json:"pose,omitempty"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
}

type Pose struct {
	X          float64   `json:"x"`
	Y          float64   `json:"y"`
	Z          float64   `json:"z"`
	R          float64   `json:"r"`
	JointAngle []float64 `json:"jointAngle"`
}

// Fetch reads the current snapshot without opening or writing to a device.
func Fetch(ctx context.Context, socket string) (Status, error) {
	client := &http.Client{
		Timeout: 800 * time.Millisecond,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://dobotlink/status", nil)
	if err != nil {
		return Status{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Status{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Status{}, fmt.Errorf("status request returned HTTP %d", res.StatusCode)
	}
	const maxSnapshot = 256 * 1024
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSnapshot+1))
	if err != nil {
		return Status{}, err
	}
	if len(body) > maxSnapshot {
		return Status{}, fmt.Errorf("status snapshot exceeds %d bytes", maxSnapshot)
	}
	var status Status
	if err := json.Unmarshal(body, &status); err != nil {
		return Status{}, fmt.Errorf("decode status snapshot: %w", err)
	}
	if status.Version == "" {
		return Status{}, fmt.Errorf("status snapshot has no bridge version")
	}
	return status, nil
}
