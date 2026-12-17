package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetup(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "HTML_DOCS_ROOT"} {
		t.Setenv(k, "")
	}
	run := func(args ...string) {
		t.Helper()
		if e := setup(args); e != nil {
			t.Fatal(e)
		}
	}
	run("init", "--dry-run")
	if files, _ := os.ReadDir(h); len(files) != 0 {
		t.Fatal("dry run wrote files")
	}
	p := filepath.Join(h, ".codex/AGENTS.md")
	if e := replaceFile(p, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		run("init", "--service=false", "--git=false", "--root", filepath.Join(h, "my docs"), "--yes")
	}
	run("skill", "update", "--yes")
	run("skill", "status")
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "existing") || strings.Count(string(b), guidance) != 1 || defaultDocs() != filepath.Join(h, "my docs") {
		t.Fatal("configuration mismatch")
	}
	s := filepath.Join(h, ".agents/skills/html-report/SKILL.md")
	if e := os.WriteFile(s, []byte("edited"), 0600); e != nil {
		t.Fatal(e)
	}
	if setup([]string{"skill", "update", "--yes"}) == nil {
		t.Fatal("missed edits")
	}
	if b, _ := os.ReadFile(s); string(b) != "edited" {
		t.Fatal("lost edits")
	}
}
func TestLinuxUnit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	h := t.TempDir()
	t.Setenv("PATH", h)
	if err := replaceFile(filepath.Join(h, "systemctl"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if e := userService(h, "/tmp/test docs", 8181); e != nil {
			t.Fatal(e)
		}
	}
	p := filepath.Join(h, ".config/systemd/user/folio-live.service")
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `-root "/tmp/test docs" -listen 127.0.0.1:8181`) {
		t.Fatal(string(b))
	}
	if e := os.WriteFile(p, []byte("custom"), 0600); e != nil {
		t.Fatal(e)
	}
	if userService(h, "/tmp/test docs", 8181) == nil {
		t.Fatal("missed modified unit")
	}
}
