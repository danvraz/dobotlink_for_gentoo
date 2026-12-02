package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"dobotlink-linux/internal/protocol2"

	"github.com/gorilla/websocket"
)

const (
	Version     = "0.1.0"
	ServiceName = "dobotlink-linux.service"
	// LabVersion is the Electron shell version DobotLab compares in full on port 8088.
	LabVersion = "6.7.8-edu-x86-64-stable.5b6d1737.d4c9b67f.202611171457"
	// NativeVersion is the Qt bridge version embedded in the shipping Windows package.
	NativeVersion = "5.13.1-win-x86-64-stable.d4c9b67f.202611171453"
)

type Config struct {
	Ports                []string
	Version              string
	InitializationWrites bool
}

type Server struct {
	ctx    context.Context
	config Config
	dev    devices
	serial atomic.Uint64
	slots  chan struct{}
	quit   atomic.Value
}

func New(ctx context.Context, config Config) *Server {
	return &Server{
		ctx: ctx, config: config,
		dev:   devices{paths: config.Ports, open: make(map[string]*connection), quiet: make(map[string]time.Time)},
		slots: make(chan struct{}, 32),
	}
}

// SetStop registers the process shutdown used by dobotlink.api.CloseDobotLink.
// Call it before serving.
func (s *Server) SetStop(stop func()) {
	s.quit.Store(stop)
}

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type params struct {
	PortName   string `json:"portName"`
	Filter     string `json:"filter"`
	ForceStop  bool   `json:"forceStop"`
	QueueStart bool   `json:"queueStart"`
	QueueStop  bool   `json:"queueStop"`
	QueueClear bool   `json:"queueClear"`
	Enable     *bool  `json:"enable"`
	Version    *byte  `json:"version"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method,omitempty"`
	WSport  int             `json:"WSport,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

var (
	missingPort    = &rpcError{-32603, "no portname, please specify an available portname."}
	invalidDevice  = &rpcError{-32605, "invalid device, please check your port."}
	occupiedDevice = &rpcError{101, "Device is occupied."}
	invalidParams  = &rpcError{-32602, "invalid params."}
	invalidMethod  = &rpcError{2, "invalid method."}
)

func (s *Server) WebSocket(port string, versionOnly bool) http.Handler {
	portNumber, _ := strconv.Atoi(port)
	upgrader := websocket.Upgrader{
		HandshakeTimeout: 3 * time.Second,
		CheckOrigin: func(r *http.Request) bool {
			switch r.Header.Get("Origin") {
			case "", "https://dobotlab.dobot.cc", "https://cdn.dobotlab.dobot.cc":
				return true
			default:
				return false
			}
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		host, destination, err := net.SplitHostPort(r.Host)
		if err != nil || destination != port || !strings.EqualFold(host, "localhost") && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "Invalid loopback Host", http.StatusForbidden)
			return
		}
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			http.Error(w, "Too many connections", http.StatusServiceUnavailable)
			return
		}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		owner := s.serial.Add(1)
		defer s.dev.releaseOwner(owner)
		ctx, cancel := context.WithCancel(s.ctx)
		defer cancel()
		stop := context.AfterFunc(ctx, func() { ws.Close() })
		defer stop()
		ws.SetReadLimit(32 * 1024)
		ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(90 * time.Second)) })
		go ping(ctx, ws)

		for {
			kind, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if kind != websocket.TextMessage {
				ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseUnsupportedData, "Expected JSON text"), time.Now().Add(time.Second))
				return
			}
			out, quit := s.handle(ctx, owner, data, portNumber, versionOnly)
			ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if err := ws.WriteJSON(out); err != nil {
				return
			}
			if quit {
				if stop, ok := s.quit.Load().(func()); ok && stop != nil {
					stop()
				}
				return
			}
		}
	})
}

func ping(ctx context.Context, ws *websocket.Conn) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(3*time.Second)) != nil {
				ws.Close()
				return
			}
		}
	}
}

func (s *Server) handle(ctx context.Context, owner uint64, data []byte, port int, versionOnly bool) (response, bool) {
	out := response{Version: "2.0"}
	if !versionOnly && port > 0 {
		out.WSport = port
	}
	var call request
	if !json.Valid(data) {
		out.Error = &rpcError{-32700, "Invalid JSON."}
		return out, false
	}
	if json.Unmarshal(data, &call) != nil || (call.Version != "2.0" && !(versionOnly && call.Version == "")) || call.Method == "" || !validID(call.ID) {
		out.Error = &rpcError{-32600, "Invalid request."}
		return out, false
	}
	out.ID = call.ID
	if versionOnly {
		out.Method = call.Method
		out.Result, out.Error = s.shell(call)
		return out, false
	}
	if call.Method == "dobotlink.api.GetVersion" {
		out.Result = map[string]any{
			"main":    map[string]string{"version": NativeVersion},
			"plugins": map[string]string{"MagicDevicePlugin": Version},
		}
		return out, false
	}
	var p params
	if len(call.Params) > 0 {
		raw := bytes.TrimSpace(call.Params)
		if !bytes.Equal(raw, []byte("null")) && (raw[0] != '{' || json.Unmarshal(raw, &p) != nil) {
			out.Error = invalidParams
			return out, false
		}
	}
	out.Result, out.Error = s.dispatch(ctx, owner, call.Method, p)
	return out, call.Method == "dobotlink.api.CloseDobotLink" && out.Error == nil
}

func validID(id json.RawMessage) bool {
	if len(id) == 0 {
		return false
	}
	if id[0] == '"' {
		var value string
		return json.Unmarshal(id, &value) == nil && len(value) <= 128
	}
	n, err := strconv.ParseInt(string(id), 10, 64)
	return err == nil && n > -(1<<53) && n < 1<<53
}

func (s *Server) dispatch(ctx context.Context, owner uint64, method string, p params) (any, *rpcError) {
	switch method {
	case "dobotlink.api.GetPluginList":
		return map[string]string{"MagicDevicePlugin": Version}, nil
	case "dobotlink.api.ShowAvailablePorts":
		return s.dev.list("", false), nil
	case "dobotlink.api.CloseDobotLink":
		return true, nil
	}
	parts := strings.Split(method, ".")
	if len(parts) != 3 || parts[0] != "dobotlink" {
		return nil, invalidMethod
	}
	model, name := parts[1], parts[2]
	if model == "api" {
		return nil, invalidMethod
	}
	if model != "Magician" && model != "MagicianLite" {
		return nil, &rpcError{1, "invalid plugin."}
	}
	switch name {
	case "SearchDobot":
		return s.dev.list(p.Filter, true), nil
	case "ConnectDobot":
		return s.dev.connect(ctx, owner, p.PortName, model)
	}
	path, con, failure := s.dev.lookup(owner, p.PortName, model)
	if failure != nil {
		return nil, failure
	}
	if name == "DisconnectDobot" {
		if s.config.InitializationWrites && p.QueueStop {
			if _, err := s.call(ctx, path, con, protocol2.Packet{ID: 241, Control: 1}); err != nil {
				return nil, serialError(err)
			}
		}
		if s.config.InitializationWrites && p.QueueClear {
			if _, err := s.call(ctx, path, con, protocol2.Packet{ID: 245, Control: 1}); err != nil {
				return nil, serialError(err)
			}
		}
		s.dev.closeConnection(path, con, false)
		return true, nil
	}
	if command, ok := readCommands[name]; ok {
		reply, err := s.call(ctx, path, con, protocol2.Packet{ID: command.id})
		if err != nil {
			return nil, serialError(err)
		}
		value := command.decode(reply.Params, model)
		if value == nil {
			return nil, &rpcError{171, "Unexpected serial reply."}
		}
		if pose, ok := value.(Pose); ok {
			s.dev.recordPose(path, con, pose)
		}
		return value, nil
	}
	return s.initialize(ctx, path, con, name, p)
}

func (s *Server) call(ctx context.Context, path string, con *connection, packet protocol2.Packet) (protocol2.Packet, error) {
	reply, err := con.port.Call(ctx, packet)
	if err != nil && !errors.Is(err, protocol2.ErrBusy) {
		slog.Warn("serial transaction failed", "model", con.model, "command", packet.ID, "error", err)
		s.dev.closeConnection(path, con, true)
	}
	return reply, err
}

func (s *Server) initialize(ctx context.Context, path string, con *connection, name string, p params) (any, *rpcError) {
	var packet protocol2.Packet
	packet.Control = 1
	switch name {
	case "QueuedCmdStop":
		packet.ID = 241
		if p.ForceStop {
			packet.ID = 242
		}
	case "QueuedCmdClear":
		packet.ID = 245
	case "QueuedCmdStart":
		packet.ID = 240
	case "SetDeviceWithL":
		if p.Enable == nil || *p.Enable || p.Version == nil || *p.Version != 0 {
			return nil, invalidParams
		}
		packet.ID = 3
		packet.Params = []byte{0, 0}
	default:
		return nil, invalidMethod
	}
	if !s.config.InitializationWrites {
		return nil, &rpcError{-32604, "Initialization writes are disabled."}
	}
	if packet.ID == 240 && !con.queueCleared {
		return nil, &rpcError{-32604, "Clear the queue before starting it."}
	}
	_, err := s.call(ctx, path, con, packet)
	if err != nil {
		return nil, serialError(err)
	}
	con.queueCleared = packet.ID == 245
	return true, nil
}
