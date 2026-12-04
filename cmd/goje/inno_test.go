package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestInnoScript(t *testing.T) {
	t.Parallel()
	script := innoScript(
		"game",
		"1.2.3-rc.1",
		"com.example.game",
		`C:\out\desktop\windows-amd64\game.exe`,
		`C:\out\release`,
		"game-1.2.3-rc.1-windows-amd64-setup",
	)
	for _, line := range []string{
		"AppId={{" + innoAppID("com.example.game") + "}",
		"AppName=game",
		"AppVersion=1.2.3-rc.1",
		`DefaultDirName={autopf}\game`,
		"PrivilegesRequired=lowest",
		`OutputDir=C:\out\release`,
		"OutputBaseFilename=game-1.2.3-rc.1-windows-amd64-setup",
		`Source: "C:\out\desktop\windows-amd64\game.exe"; DestDir: "{app}"; Flags: ignoreversion`,
		`Name: "{autoprograms}\game"; Filename: "{app}\game.exe"`,
		`Name: "{autodesktop}\game"; Filename: "{app}\game.exe"; Tasks: desktopicon`,
		`Name: desktopicon; Description: "Create a &desktop shortcut"; Flags: unchecked`,
	} {
		if !strings.Contains(script, "\n"+line+"\n") {
			t.Errorf("script lacks the line %q:\n%s", line, script)
		}
	}
	if strings.Contains(script, "[Code]") || strings.Contains(script, "admin") {
		t.Error("script has code or administrator rights")
	}
}

func TestInnoAppID(t *testing.T) {
	t.Parallel()
	id := innoAppID("com.example.game")
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).
		MatchString(id) {
		t.Errorf("AppId %q is not a version 5 UUID", id)
	}
	if id != innoAppID("com.example.game") || id == innoAppID("com.example.other") {
		t.Error("AppId is not a stable function of the bundle ID")
	}
}
