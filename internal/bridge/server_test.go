package bridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWindowsCompatibleHandshake(t *testing.T) {
	t.Setenv("DOBOTLINK_CONFIG", t.TempDir()+"/config.json")
	server := New(t.Context(), Config{Version: LabVersion})
	stopped := make(chan struct{})
	server.SetStop(func() {
		select {
		case <-stopped:
		default:
			close(stopped)
		}
	})

	setup := newSocket(t, server, true)
	robot := newSocket(t, server, false)
	defer setup.Close()
	defer robot.Close()

	version := call(t, setup, map[string]any{
		"method": "dobotlink.api.GetVersion",
		"id":     1,
	})
	if version["method"] != "dobotlink.api.GetVersion" {
		t.Fatalf("setup response = %#v", version)
	}
	if _, ok := version["WSport"]; ok {
		t.Fatalf("setup response included WSport: %#v", version)
	}
	mainVersion := version["result"].(map[string]any)["main"].(map[string]any)["version"]
	if mainVersion != LabVersion {
		t.Fatalf("setup version = %#v", version["result"])
	}

	withParams := call(t, setup, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.GetVersion",
		"params":  map[string]any{},
		"id":      "python-1",
	})
	if withParams["id"] != "python-1" {
		t.Fatalf("id = %#v", withParams["id"])
	}

	firmware := call(t, setup, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.OpenFirmwareWin",
		"params":  true,
		"id":      4,
	})
	errObj := firmware["error"].(map[string]any)
	if errObj["code"].(float64) != -32601 || firmware["method"] != "dobotlink.api.OpenFirmwareWin" {
		t.Fatalf("firmware response = %#v", firmware)
	}

	robotVersion := call(t, robot, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.GetVersion",
		"id":      7,
	})
	if _, ok := robotVersion["method"]; ok {
		t.Fatalf("robot response echoed method: %#v", robotVersion)
	}
	if int(robotVersion["WSport"].(float64)) != portOf(t, robot) {
		t.Fatalf("WSport = %#v", robotVersion["WSport"])
	}
	native := robotVersion["result"].(map[string]any)
	if native["main"].(map[string]any)["version"] != NativeVersion {
		t.Fatalf("native version = %#v", native)
	}
	plugins := native["plugins"].(map[string]any)
	if plugins["MagicDevicePlugin"] != Version {
		t.Fatalf("plugins = %#v", plugins)
	}

	missingVersion := call(t, robot, map[string]any{"method": "dobotlink.api.GetVersion", "id": 8})
	if missingVersion["error"].(map[string]any)["code"].(float64) != -32600 {
		t.Fatalf("missing jsonrpc = %#v", missingVersion)
	}

	ports := call(t, robot, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.Magician.SearchDobot",
		"params":  nil,
		"id":      2,
	})
	searchRaw := ports["result"]
	searchPorts, ok := searchRaw.([]any)
	if !ok {
		t.Fatalf("search result is not an array: %#v", ports["result"])
	}
	for _, sp := range searchPorts {
		port, ok := sp.(map[string]any)
		if !ok {
			t.Fatalf("search port entry is not an object: %#v", sp)
		}
		if _, ok := port["portName"]; !ok {
			t.Fatalf("search port missing portName: %#v", sp)
		}
	}
	listed := call(t, robot, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.ShowAvailablePorts",
		"id":      3,
	})
	var listedPorts []any
	switch p := listed["result"].(type) {
	case []any:
		listedPorts = p
	default:
		t.Fatalf("ports result is not an array: %#v", listed["result"])
	}
	for _, portEntry := range listedPorts {
		port, ok := portEntry.(map[string]any)
		if !ok {
			t.Fatalf("port entry is not an object: %#v", portEntry)
		}
		if _, ok := port["portName"]; !ok {
			t.Fatalf("port missing portName: %#v", portEntry)
		}
	}

	closed := call(t, robot, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.CloseDobotLink",
		"id":      9,
	})
	if closed["result"] != true {
		t.Fatalf("close = %#v", closed)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("CloseDobotLink did not stop the bridge")
	}
}

func TestSetupRejectsForeignOrigin(t *testing.T) {
	server := New(t.Context(), Config{Version: LabVersion})
	httpServer := httptest.NewServer(socketHandler(server, true))
	t.Cleanup(httpServer.Close)
	header := http.Header{"Origin": []string{"https://example.invalid"}}
	_, res, err := websocket.DefaultDialer.Dial(wsURL(httpServer), header)
	if err == nil {
		t.Fatal("accepted a foreign Origin")
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %v, err = %v", res, err)
	}
}

func TestShellConfigRoundTrip(t *testing.T) {
	t.Setenv("DOBOTLINK_CONFIG", t.TempDir()+"/config.json")
	t.Setenv("DOBOTLINK_MANAGE_LOGIN", "")
	server := New(t.Context(), Config{Version: LabVersion})
	conn := newSocket(t, server, true)
	defer conn.Close()
	current := call(t, conn, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.GetConfig",
		"params":  "openAtLogin",
		"id":      1,
	})
	if current["result"] != false {
		t.Fatalf("default openAtLogin = %#v", current)
	}
	updated := call(t, conn, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.SetOpenAtLoginStatus",
		"params":  true,
		"id":      2,
	})
	if updated["result"] != true {
		t.Fatalf("set login = %#v", updated)
	}
	again := call(t, conn, map[string]any{
		"jsonrpc": "2.0",
		"method":  "dobotlink.api.GetConfig",
		"params":  "openAtLogin",
		"id":      3,
	})
	if again["result"] != true {
		t.Fatalf("stored openAtLogin = %#v", again)
	}
}

func newSocket(t *testing.T, server *Server, setup bool) *websocket.Conn {
	t.Helper()
	httpServer := httptest.NewServer(socketHandler(server, setup))
	t.Cleanup(httpServer.Close)
	header := http.Header{"Origin": []string{"https://dobotlab.dobot.cc"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL(httpServer), header)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func socketHandler(server *Server, setup bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, port := splitHost(r.Host)
		server.WebSocket(port, setup).ServeHTTP(w, r)
	})
}

func splitHost(hostport string) (string, string) {
	host, port, ok := strings.Cut(hostport, ":")
	if !ok {
		return hostport, ""
	}
	return host, port
}

func wsURL(server *httptest.Server) string {
	return "ws" + strings.TrimPrefix(server.URL, "http") + "/"
}

func call(t *testing.T, conn *websocket.Conn, payload map[string]any) map[string]any {
	t.Helper()
	if err := conn.WriteJSON(payload); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := conn.ReadJSON(&response); err != nil {
		t.Fatal(err)
	}
	if response["jsonrpc"] != "2.0" {
		encoded, _ := json.Marshal(response)
		t.Fatalf("response = %s", encoded)
	}
	return response
}

func portOf(t *testing.T, conn *websocket.Conn) int {
	t.Helper()
	_, port, _ := strings.Cut(conn.RemoteAddr().String(), ":")
	number, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	return number
}
