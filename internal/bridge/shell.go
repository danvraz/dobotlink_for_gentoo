package bridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

var internalError = &rpcError{-32606, "internal error."}

var shellMu sync.Mutex

type shellSettings struct {
	OpenAtLogin     bool `json:"openAtLogin"`
	AutoUpdate      bool `json:"autoUpdate"`
	DobotlinkLogger bool `json:"dobotlinkLogger"`
}

func defaultShellSettings() shellSettings {
	return shellSettings{AutoUpdate: true}
}

func (s *Server) shell(call request) (any, *rpcError) {
	switch methodName(call.Method) {
	case "GetVersion":
		return map[string]any{"main": map[string]string{"version": s.config.Version}}, nil
	case "GetConfig":
		return getShellConfig(call.Params)
	case "SetConfig":
		return setShellConfig(call.Params)
	case "SetOpenAtLoginStatus":
		return setOpenAtLogin(call.Params)
	case "SetTrayMenuItem", "OpenDobotlinkHelp", "OpenAboutWin":
		return true, nil
	case "OpenFirmwareWin":
		slog.Info("firmware window requested; Linux bridge has no firmware flasher")
		return nil, &rpcError{-32601, "Firmware tools are not available in DobotLink Linux."}
	case "OpenFileDialog":
		return nil, &rpcError{-32601, "File selection is not available in DobotLink Linux."}
	case "DownloadDobotlab":
		return nil, &rpcError{-32601, "DobotLab download is not available in DobotLink Linux."}
	case "FeedbackSuggestion":
		return nil, &rpcError{-32601, "Feedback upload is not available in DobotLink Linux."}
	default:
		return nil, invalidMethod
	}
}

func methodName(method string) string {
	if i := strings.LastIndex(method, "."); i >= 0 {
		return method[i+1:]
	}
	return method
}

func getShellConfig(raw json.RawMessage) (any, *rpcError) {
	key, ok := jsonString(raw)
	if !ok {
		return nil, invalidParams
	}
	settings, err := loadShellSettings()
	if err != nil {
		return nil, internalError
	}
	switch key {
	case "openAtLogin":
		return settings.OpenAtLogin, nil
	case "autoUpdate":
		return settings.AutoUpdate, nil
	case "dobotlinkLogger":
		return settings.DobotlinkLogger, nil
	default:
		return nil, invalidParams
	}
}

func setShellConfig(raw json.RawMessage) (any, *rpcError) {
	var update struct {
		Key string          `json:"key"`
		Val json.RawMessage `json:"val"`
	}
	if json.Unmarshal(bytes.TrimSpace(raw), &update) != nil || update.Key == "" || len(update.Val) == 0 {
		return nil, invalidParams
	}
	value, ok := jsonBool(update.Val)
	if !ok {
		return nil, invalidParams
	}
	shellMu.Lock()
	defer shellMu.Unlock()
	settings, err := loadShellSettingsLocked()
	if err != nil {
		return nil, internalError
	}
	switch update.Key {
	case "openAtLogin":
		settings.OpenAtLogin = value
	case "autoUpdate":
		settings.AutoUpdate = value
	case "dobotlinkLogger":
		settings.DobotlinkLogger = value
	default:
		return nil, invalidParams
	}
	if err := saveShellSettingsLocked(settings); err != nil {
		return nil, internalError
	}
	return true, nil
}

func setOpenAtLogin(raw json.RawMessage) (any, *rpcError) {
	value, ok := jsonBool(raw)
	if !ok {
		return nil, invalidParams
	}
	shellMu.Lock()
	defer shellMu.Unlock()
	settings, err := loadShellSettingsLocked()
	if err != nil {
		return nil, internalError
	}
	settings.OpenAtLogin = value
	if err := saveShellSettingsLocked(settings); err != nil {
		return nil, internalError
	}
	if os.Getenv("DOBOTLINK_MANAGE_LOGIN") == "1" {
		action := "disable"
		if value {
			action = "enable"
		}
		if err := systemctlUser(action, ServiceName); err != nil {
			return nil, &rpcError{-32606, "Could not update the login service."}
		}
	}
	return true, nil
}

func jsonString(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var value string
	if json.Unmarshal(raw, &value) != nil || value == "" {
		return "", false
	}
	return value, true
}

func jsonBool(raw json.RawMessage) (bool, bool) {
	switch string(bytes.TrimSpace(raw)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

func loadShellSettings() (shellSettings, error) {
	shellMu.Lock()
	defer shellMu.Unlock()
	return loadShellSettingsLocked()
}

func loadShellSettingsLocked() (shellSettings, error) {
	settings := defaultShellSettings()
	path, err := shellConfigPath()
	if err != nil {
		return settings, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if json.Unmarshal(data, &settings) != nil {
		return defaultShellSettings(), errors.New("invalid DobotLink settings")
	}
	return settings, nil
}

func saveShellSettingsLocked(settings shellSettings) error {
	path, err := shellConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func shellConfigPath() (string, error) {
	if path := os.Getenv("DOBOTLINK_CONFIG"); path != "" {
		if !filepath.IsAbs(path) {
			return "", errors.New("DOBOTLINK_CONFIG must be absolute")
		}
		return path, nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "dobotlink", "config.json"), nil
}

func systemctlUser(action, unit string) error {
	cmd := exec.Command("systemctl", "--user", action, unit)
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR=/run/user/"+strconv.Itoa(os.Getuid()))
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
