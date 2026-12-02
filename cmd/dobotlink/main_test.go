package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuiBinaryUsesOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dobotlink-app")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOBOTLINK_APP", path)
	got, ok := guiBinary()
	if !ok || got != path {
		t.Fatalf("guiBinary() = %q, %v", got, ok)
	}
}

func TestLaunchURL(t *testing.T) {
	accepted := []string{"", "DobotLink://", "dobotlink://", "DOBOTLINK:///", "dobotlink:///"}
	for _, raw := range accepted {
		if err := launchURL(raw); err != nil {
			t.Fatalf("launchURL(%q) = %v", raw, err)
		}
	}
	rejected := []string{"https://dobotlab.dobot.cc", "dobotlink://arm", "dobotlink://localhost/start", "dobotlink:start"}
	for _, raw := range rejected {
		if err := launchURL(raw); err == nil {
			t.Fatalf("launchURL(%q) accepted an unexpected URL", raw)
		}
	}
}

func TestInstallFilesRegistersHandler(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := installFiles(home, exe); err != nil {
		t.Fatal(err)
	}
	unit, err := os.ReadFile(filepath.Join(home, ".config", "systemd", "user", "dobotlink-linux.service"))
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(home, ".local", "bin", "dobotlink")
	if !strings.Contains(string(unit), dest+" serve --socket") || strings.Contains(string(unit), "@BIN@") {
		t.Fatalf("unit = %s", unit)
	}
	desktop, err := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "dobotlink.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(desktop), "MimeType=x-scheme-handler/dobotlink;") || !strings.Contains(string(desktop), dest+" launch %u") {
		t.Fatalf("desktop = %s", desktop)
	}
	mime, err := os.ReadFile(filepath.Join(home, ".config", "mimeapps.list"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mime), "x-scheme-handler/dobotlink=dobotlink.desktop") {
		t.Fatalf("mimeapps = %s", mime)
	}
}

func TestSchemeHandlerPreservesOtherAssociations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mimeapps.list")
	original := "[Default Applications]\ntext/html=zen.desktop\n\n[Added Associations]\nx-scheme-handler/https=zen.desktop;\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	if err := setSchemeHandler(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{
		"text/html=zen.desktop",
		"x-scheme-handler/dobotlink=dobotlink.desktop",
		"[Added Associations]",
		"x-scheme-handler/https=zen.desktop;",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("mimeapps missing %q:\n%s", want, text)
		}
	}
	if err := setSchemeHandler(path); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != text {
		t.Fatalf("second registration changed mimeapps:\n%s", again)
	}
}
