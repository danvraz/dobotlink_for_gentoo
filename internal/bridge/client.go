// Package bridge implements the WebSocket client for the DobotLink bridge.
//
// It speaks the verified DobotLink JSON-RPC 2.0 protocol over WebSocket on
// port 9090, matching the message formats in internal/bridge/server.go.
//
// Verified methods:
//   - dobotlink.api.GetVersion
//   - dobotlink.api.ShowAvailablePorts
//   - dobotlink.Magician.SearchDobot
//   - dobotlink.Magician.ConnectDobot
//   - dobotlink.Magician.GetPose (Protocol v2 ID 10)
//   - dobotlink.Magician.DisconnectDobot
//   - dobotlink.Magician.QueuedCmdStart/Stop/Clear
//
// Physical joint commanding is NOT a verified WebSocket method. In physical
// mode, the TUI reads telemetry only. To command joints on the physical robot,
// use the bridge's POST /command endpoint (Unix control socket) or the
// DobotLink browser UI.
package bridge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/gorilla/websocket"

	"dobotlink-linux/internal/kinematics"
	"dobotlink-linux/internal/robot"
)

// Client is a WebSocket client for the DobotLink bridge.
type Client struct {
	url        string
	conn       *websocket.Conn
	connected  bool
	id         uint64
	serialPort string
}

// NewClient creates a new bridge client.
func NewClient(bridgeURL, serialPort string) *Client {
	return &Client{
		url:        bridgeURL,
		serialPort: serialPort,
	}
}

// Connect establishes a WebSocket connection to the bridge.
func (c *Client) Connect() error {
	u, err := url.Parse(c.url)
	if err != nil {
		return fmt.Errorf("parse bridge URL: %w", err)
	}

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return fmt.Errorf("dial bridge: %w", err)
	}

	c.conn = conn
	c.connected = true
	return nil
}

// Close closes the WebSocket connection.
func (c *Client) Close() error {
	if c.conn != nil {
		c.connected = false
		return c.conn.Close()
	}
	return nil
}

// Connected returns true if the client is connected.
func (c *Client) Connected() bool {
	return c.connected
}

// SetSerialPort sets the serial port for subsequent commands.
func (c *Client) SetSerialPort(port string) {
	c.serialPort = port
}

// request sends a JSON-RPC request and waits for the response.
func (c *Client) request(method string, params interface{}) (json.RawMessage, error) {
	if !c.connected || c.conn == nil {
		return nil, fmt.Errorf("not connected to bridge")
	}

	id := c.nextID()
	req := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"id":      id,
	}
	if params != nil {
		req["params"] = params
	}

	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
		c.connected = false
		return nil, fmt.Errorf("send request: %w", err)
	}

	c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, msg, err := c.conn.ReadMessage()
	if err != nil {
		c.connected = false
		return nil, fmt.Errorf("read response: %w", err)
	}

	var resp struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      interface{}     `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(msg, &resp); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	if resp.Error != nil {
		return nil, fmt.Errorf("bridge error (code %d): %s", resp.Error.Code, resp.Error.Message)
	}

	return resp.Result, nil
}

func (c *Client) nextID() uint64 {
	c.id++
	return c.id
}

// GetVersion queries the bridge version.
func (c *Client) GetVersion() (string, error) {
	result, err := c.request("dobotlink.api.GetVersion", nil)
	if err != nil {
		return "", err
	}
	var version struct {
		Main struct {
			Version string `json:"version"`
		} `json:"main"`
	}
	if err := json.Unmarshal(result, &version); err != nil {
		return "", fmt.Errorf("parse version: %w", err)
	}
	return version.Main.Version, nil
}

// ShowAvailablePorts lists available serial ports.
func (c *Client) ShowAvailablePorts() ([]robot.Device, error) {
	result, err := c.request("dobotlink.api.ShowAvailablePorts", nil)
	if err != nil {
		return nil, err
	}
	var ports []struct {
		PortName    string `json:"portName"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := json.Unmarshal(result, &ports); err != nil {
		return nil, fmt.Errorf("parse ports: %w", err)
	}
	devices := make([]robot.Device, len(ports))
	for i, p := range ports {
		devices[i] = robot.Device{
			PortName:    p.PortName,
			Description: p.Description,
			Status:      p.Status,
		}
	}
	return devices, nil
}

// SearchDobot searches for Dobots on the given port filter.
func (c *Client) SearchDobot(filter string) ([]robot.Device, error) {
	params := map[string]interface{}{}
	if filter != "" {
		params["filter"] = filter
	}
	result, err := c.request("dobotlink.Magician.SearchDobot", params)
	if err != nil {
		return nil, err
	}
	var ports []struct {
		PortName    string `json:"portName"`
		Description string `json:"description"`
		Status      string `json:"status"`
		Model       string `json:"model"`
	}
	if err := json.Unmarshal(result, &ports); err != nil {
		return nil, fmt.Errorf("parse search results: %w", err)
	}
	devices := make([]robot.Device, len(ports))
	for i, p := range ports {
		devices[i] = robot.Device{
			PortName:    p.PortName,
			Description: p.Description,
			Status:      p.Status,
			Model:       p.Model,
		}
	}
	return devices, nil
}

// ConnectDobot connects to a Dobot on the given serial port.
func (c *Client) ConnectDobot(portName string) error {
	params := map[string]interface{}{
		"portName": portName,
	}
	_, err := c.request("dobotlink.Magician.ConnectDobot", params)
	return err
}

// DisconnectDobot disconnects from the Dobot.
func (c *Client) DisconnectDobot() error {
	_, err := c.request("dobotlink.Magician.DisconnectDobot", nil)
	return err
}

// GetPose queries the current robot pose and joint angles.
// The bridge responds with Protocol v2 GetPose (ID 10) data decoded into:
//   x, y, z, r (floats in meters, radians)
//   jointAngle (array of 4 floats in degrees)
func (c *Client) GetPose() (*robot.State, error) {
	result, err := c.request("dobotlink.Magician.GetPose", nil)
	if err != nil {
		return nil, err
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(result, &raw); err != nil {
		return nil, fmt.Errorf("parse pose: %w", err)
	}

	state := robot.NewState()
	state.Connected = true
	state.LastUpdate = time.Now()
	state.Stale = false
	state.SerialPort = c.serialPort

	if v, ok := raw["x"]; ok {
		if f, ok := v.(float64); ok {
			state.X = f * 1000 // meters to millimeters
		}
	}
	if v, ok := raw["y"]; ok {
		if f, ok := v.(float64); ok {
			state.Y = f * 1000
		}
	}
	if v, ok := raw["z"]; ok {
		if f, ok := v.(float64); ok {
			state.Z = f * 1000
		}
	}
	if v, ok := raw["r"]; ok {
		if f, ok := v.(float64); ok {
			state.R = f * 180 / 3.141592653589793 // radians to degrees
		}
	}
	if v, ok := raw["jointAngle"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for i, val := range arr {
				if i >= 5 {
					break
				}
				if f, ok := val.(float64); ok {
					switch i {
					case 0:
						state.J1 = f
					case 1:
						state.J2 = f
					case 2:
						state.J3 = f
					case 3:
						state.J4 = f
					case 4:
						state.J5 = f
					}
				}
			}
		}
	}

	// Update Cartesian from forward kinematics for consistency
	j := state.ToKinematics()
	pose := kinematics.ForwardKinematics(j)
	state.FromPose(pose)

	return &state, nil
}

// QueuedCmdStart starts the command queue (requires --initialization-writes).
func (c *Client) QueuedCmdStart() error {
	_, err := c.request("dobotlink.Magician.QueuedCmdStart", nil)
	return err
}

// QueuedCmdStop stops the command queue.
func (c *Client) QueuedCmdStop() error {
	_, err := c.request("dobotlink.Magician.QueuedCmdStop", nil)
	return err
}

// QueuedCmdClear clears the command queue.
func (c *Client) QueuedCmdClear() error {
	_, err := c.request("dobotlink.Magician.QueuedCmdClear", nil)
	return err
}
