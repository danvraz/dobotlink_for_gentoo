package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dobotlink-linux/internal/bridge"
	"dobotlink-linux/packaging"
)

func install(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	login := flags.Bool("login", false, "also start the bridge at graphical login")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected install arguments")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err = installFiles(home, exe); err != nil {
		return err
	}
	if err = systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if *login {
		if err = systemctl(ctx, "enable"); err != nil {
			return err
		}
	}
	if _, err = exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command("update-desktop-database", filepath.Join(home, ".local", "share", "applications")).Run()
	}
	fmt.Println("DobotLink installed for this user")
	fmt.Println("Browser Start opens DobotLink:// and starts the bridge on ports 8088 and 9090")
	fmt.Println("Login autostart is off; pass --login to match a Windows open-at-login choice")
	return systemctl(ctx, "start")
}

func installFiles(home, exe string) error {
	dest := filepath.Join(home, ".local", "bin", "dobotlink")
	if strings.ContainsAny(dest, " \t\n") {
		return errors.New("install path contains whitespace")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	if err := copyExecutable(exe, dest); err != nil {
		return err
	}
	appDir := filepath.Join(home, ".local", "share", "applications")
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(unitDir, 0755); err != nil {
		return err
	}
	replacer := strings.NewReplacer("@BIN@", dest)
	files := []struct{ path, content string }{
		{filepath.Join(unitDir, bridge.ServiceName), replacer.Replace(packaging.UserService)},
		{filepath.Join(appDir, "dobotlink.desktop"), replacer.Replace(packaging.Desktop)},
		{filepath.Join(appDir, "dobotlink-app.desktop"), replacer.Replace(packaging.StatusDesktop)},
	}
	_ = os.Remove(filepath.Join(appDir, "dobotlink-status.desktop"))
	for _, file := range files {
		if err := os.WriteFile(file.path, []byte(file.content), 0644); err != nil {
			return err
		}
	}
	return setSchemeHandler(filepath.Join(home, ".config", "mimeapps.list"))
}

func copyExecutable(src, dest string) error {
	inInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if destInfo, err := os.Stat(dest); err == nil && os.SameFile(inInfo, destInfo) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	temp := dest + ".new"
	out, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(temp)
		return err
	}
	if err = out.Close(); err != nil {
		os.Remove(temp)
		return err
	}
	return os.Rename(temp, dest)
}

func setSchemeHandler(path string) error {
	const key = "x-scheme-handler/dobotlink="
	const line = "x-scheme-handler/dobotlink=dobotlink.desktop"
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	lines := strings.Split(text, "\n")
	section := -1
	for i, current := range lines {
		if current == "[Default Applications]" {
			section = i
			break
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if section < 0 {
		text = strings.TrimRight(text, "\n")
		if text != "" {
			text += "\n\n"
		}
		text += "[Default Applications]\n" + line + "\n"
		return os.WriteFile(path, []byte(text), 0644)
	}
	end := len(lines)
	for i := section + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "[") {
			end = i
			break
		}
	}
	replaced := false
	for i := section + 1; i < end; i++ {
		if strings.HasPrefix(lines[i], key) {
			lines[i] = line
			replaced = true
		}
	}
	if !replaced {
		lines = append(lines[:section+1], append([]string{line}, lines[section+1:]...)...)
	}
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return os.WriteFile(path, []byte(out), 0644)
}
