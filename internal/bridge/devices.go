package bridge

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"dobotlink-linux/internal/protocol2"
)

type PortInfo struct {
	Name        string `json:"portName"`
	Description string `json:"description"`
	Status      string `json:"status,omitempty"`
}

type candidate struct {
	PortInfo
	path string
}

type connection struct {
	owner        uint64
	model        string
	port         *protocol2.Port
	file         fs.FileInfo
	pose         *Pose
	updatedAt    time.Time
	queueCleared bool
}

type devices struct {
	paths []string
	mu    sync.Mutex
	open  map[string]*connection
	quiet map[string]time.Time
}

var usbBridges = map[string]string{
	"10c4:ea60": "CP210x USB to UART Bridge",
	"1a86:7523": "USB Serial Device (CH340)",
	"1a86:5523": "USB Serial Device (CH341)",
	"1a86:55d4": "USB Serial Device (QinHeng CH340)",
	"0403:6001": "USB Serial Device (FTDI)",
	"f055:9800": "Pyboard USB Serial Device",
}

func usbDescription(tty string) string {
	path, err := filepath.EvalSymlinks(filepath.Join("/sys/class/tty", tty, "device"))
	if err != nil {
		return ""
	}
	for path != "/sys" && path != "/" {
		vid, _ := os.ReadFile(filepath.Join(path, "idVendor"))
		pid, _ := os.ReadFile(filepath.Join(path, "idProduct"))
		if len(vid) > 0 && len(pid) > 0 {
			return usbBridges[strings.TrimSpace(string(vid))+":"+strings.TrimSpace(string(pid))]
		}
		path = filepath.Dir(path)
	}
	return ""
}

func (d *devices) candidates() []candidate {
	byName := make(map[string]candidate)
	if len(d.paths) == 0 {
		entries, _ := os.ReadDir("/sys/class/tty")
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, "ttyUSB") && !strings.HasPrefix(name, "ttyACM") {
				continue
			}
			if description := usbDescription(name); description != "" {
				byName[name] = candidate{PortInfo{Name: name, Description: description}, filepath.Join("/dev", name)}
			}
		}
	}
	for _, path := range d.paths {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || info.Mode()&fs.ModeCharDevice == 0 {
			continue
		}
		name := filepath.Base(path)
		description := usbDescription(filepath.Base(resolved))
		if description == "" {
			description = "USB Serial Device"
		}
		byName[name] = candidate{PortInfo{Name: name, Description: description}, resolved}
	}
	result := make([]candidate, 0, len(byName))
	for _, port := range byName {
		result = append(result, port)
	}
	slices.SortFunc(result, func(a, b candidate) int { return strings.Compare(a.Name, b.Name) })
	return result
}

func (d *devices) list(filter string, status bool) []PortInfo {
	ports := d.candidates()
	excluded := strings.Fields(strings.ToLower(filter))
	results := make([]PortInfo, 0, len(ports))
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reapLocked()
nextPort:
	for _, port := range ports {
		for _, word := range excluded {
			if strings.Contains(strings.ToLower(port.Name), word) {
				continue nextPort
			}
		}
		info := port.PortInfo
		if status {
			info.Status = "unconnected"
			if d.open[port.path] != nil {
				info.Status = "connected"
			}
		}
		results = append(results, info)
	}
	return results
}

func (d *devices) resolve(name string) (candidate, *rpcError) {
	if name == "" {
		return candidate{}, missingPort
	}
	for _, port := range d.candidates() {
		if name == port.Name {
			return port, nil
		}
	}
	return candidate{}, invalidDevice
}

func (d *devices) connect(ctx context.Context, owner uint64, name, model string) (any, *rpcError) {
	port, failure := d.resolve(name)
	if failure != nil {
		return nil, failure
	}
	d.mu.Lock()
	d.reapLocked()
	if existing := d.open[port.path]; existing != nil {
		d.mu.Unlock()
		if existing.owner == owner && existing.model == model {
			return nil, &rpcError{102, "Device already connected."}
		}
		return nil, occupiedDevice
	}
	if time.Now().Before(d.quiet[port.path]) {
		d.mu.Unlock()
		return nil, &rpcError{17, "Wait for the serial port to settle before reconnecting."}
	}
	file, err := os.Stat(port.path)
	if err != nil {
		d.mu.Unlock()
		return nil, serialError(err)
	}
	serial, err := protocol2.Open(port.path)
	if err != nil {
		d.mu.Unlock()
		slog.Warn("serial open failed", "port", name, "error", err)
		return nil, serialError(err)
	}
	con := &connection{owner: owner, model: model, port: serial, file: file}
	d.open[port.path] = con
	d.mu.Unlock()

	product, err := serial.Call(ctx, protocol2.Packet{ID: 7})
	if err != nil || parameterString(product.Params) != model {
		d.closeConnection(port.path, con, err != nil)
		slog.Info("device identity check failed", "port", name, "model", model, "error", err)
		if err != nil {
			return nil, serialError(err)
		}
		return nil, &rpcError{100, "Device model does not match the requested product."}
	}
	slog.Info("device connected", "port", name, "model", model)
	return map[string]string{"productName": "", "firmwareName": "Dobot", "firmwareVersion": ""}, nil
}

func (d *devices) lookup(owner uint64, name, model string) (string, *connection, *rpcError) {
	port, failure := d.resolve(name)
	if failure != nil {
		return "", nil, failure
	}
	d.mu.Lock()
	d.reapLocked()
	con := d.open[port.path]
	d.mu.Unlock()
	if con == nil || con.model != model {
		return "", nil, invalidDevice
	}
	if owner != con.owner {
		return "", nil, occupiedDevice
	}
	return port.path, con, nil
}

func (d *devices) closeConnection(path string, wanted *connection, failed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.open[path] == wanted {
		wanted.port.Close()
		delete(d.open, path)
		if failed {
			d.quiet[path] = time.Now().Add(600 * time.Millisecond)
		}
	}
}

func (d *devices) reapLocked() {
	for path, con := range d.open {
		info, err := os.Stat(path)
		if err != nil || !os.SameFile(info, con.file) {
			con.port.Close()
			delete(d.open, path)
		}
	}
	now := time.Now()
	for path, until := range d.quiet {
		if !now.Before(until) {
			delete(d.quiet, path)
		}
	}
}

func (d *devices) recordPose(path string, con *connection, pose Pose) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.open[path] == con {
		con.pose = &pose
		con.updatedAt = time.Now().UTC()
	}
}

func (d *devices) releaseOwner(owner uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for path, con := range d.open {
		if con.owner == owner {
			con.port.Close()
			delete(d.open, path)
		}
	}
}

func serialError(err error) *rpcError {
	switch {
	case errors.Is(err, protocol2.ErrBusy):
		return occupiedDevice
	case errors.Is(err, protocol2.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return &rpcError{150, "Communication timeout."}
	case errors.Is(err, fs.ErrPermission):
		return &rpcError{5, "Permission denied opening serial port."}
	case errors.Is(err, fs.ErrNotExist):
		return invalidDevice
	default:
		return &rpcError{6, "Serial port communication failed."}
	}
}
