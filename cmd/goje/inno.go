package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// writeSetup writes the Windows installer, output, by running ISCC on a script generated from
// the game's executable in dir. The installer is not reproducible.
func writeSetup(ctx context.Context, output, dir, name, version, id string) (err error) {
	iscc, err := findISCC()
	if err != nil {
		return err
	}
	exe, err := filepath.Abs(filepath.Join(dir, name+".exe"))
	if err != nil {
		return fmt.Errorf("resolve %s: %w", name+".exe", err)
	}
	release, err := filepath.Abs(filepath.Dir(output))
	if err != nil {
		return fmt.Errorf("resolve %s: %w", output, err)
	}
	base := strings.TrimSuffix(filepath.Base(output), ".exe")
	script, err := os.CreateTemp("", "goje-setup-*.iss")
	if err != nil {
		return fmt.Errorf("create installer script: %w", err)
	}
	defer func() { err = errors.Join(err, os.Remove(script.Name())) }()
	_, err = script.WriteString(innoScript(name, version, id, exe, release, base))
	if err = errors.Join(err, script.Close()); err != nil {
		return fmt.Errorf("write installer script: %w", err)
	}
	return runTool(ctx, iscc, "/Q", script.Name())
}

// findISCC looks for the Inno Setup compiler on PATH and at its default install paths.
func findISCC() (string, error) {
	if path, err := exec.LookPath("ISCC.exe"); err == nil {
		return path, nil
	}
	for _, root := range []string{
		os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"),
		filepath.Join(os.Getenv("LocalAppData"), "Programs"),
	} {
		if root == "" {
			continue
		}
		path := filepath.Join(root, "Inno Setup 6", "ISCC.exe")
		if _, err := os.Stat(path); err == nil { // #nosec G703 -- Fixed install locations.
			return path, nil
		}
	}
	return "", errors.New("the Windows installer needs Inno Setup 6: " +
		"ISCC.exe is on neither PATH nor its default install path; install it from https://jrsoftware.org/isinfo.php")
}

// innoAppID derives the installer's AppId from the bundle ID as a version 5 style UUID: the first
// 16 bytes of the SHA-256 of a fixed prefix and the ID, with the version and variant bits set.
// The same ID always gives the same AppId, so a later installer upgrades an earlier one in place.
func innoAppID(id string) string {
	sum := sha256.Sum256([]byte("goje-installer:" + id))
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

// innoScript returns the Inno Setup script of a per-user installer. It has no [Code] section
// and needs no administrator rights. Inno reads a script without a byte order mark as ANSI, so
// the script starts with one to keep non-ASCII paths intact.
func innoScript(name, version, id, exe, release, base string) string {
	return fmt.Sprintf("\ufeff"+`[Setup]
; A literal opening brace is written twice in Inno Setup.
AppId={{%[1]s}
AppName=%[2]s
AppVersion=%[3]s
DefaultDirName={autopf}\%[2]s
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\%[2]s.exe
OutputDir=%[5]s
OutputBaseFilename=%[6]s
Compression=lzma2
SolidCompression=yes

[Tasks]
Name: desktopicon; Description: "Create a &desktop shortcut"; Flags: unchecked

[Files]
Source: "%[4]s"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\%[2]s"; Filename: "{app}\%[2]s.exe"
Name: "{autodesktop}\%[2]s"; Filename: "{app}\%[2]s.exe"; Tasks: desktopicon
`, innoAppID(id), name, version, exe, release, base)
}
