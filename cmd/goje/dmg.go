package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// writeDMG writes a disk image named after the game that holds the app in dir and a link to
// /Applications. The image is not reproducible. GOJE_CODESIGN_IDENTITY, if set, signs it.
func writeDMG(ctx context.Context, output, dir, name string) error {
	if _, err := exec.LookPath("hdiutil"); err != nil {
		return fmt.Errorf("the disk image needs hdiutil, which ships with macOS: %w", err)
	}
	stage, err := os.MkdirTemp("", "goje-dmg-")
	if err != nil {
		return fmt.Errorf("create staging folder: %w", err)
	}
	return errors.Join(createDMG(ctx, output, dir, name, stage), os.RemoveAll(stage))
}

func createDMG(ctx context.Context, output, dir, name, stage string) error {
	// ditto keeps the bundle's signature and extended attributes intact.
	app := filepath.Join(stage, name+".app")
	if err := runTool(ctx, "ditto", filepath.Join(dir, name+".app"), app); err != nil {
		return err
	}
	if err := os.Symlink("/Applications", filepath.Join(stage, "Applications")); err != nil {
		return fmt.Errorf("link Applications: %w", err)
	}
	err := runTool(
		ctx,
		"hdiutil",
		"create",
		"-volname",
		name,
		"-srcfolder",
		stage,
		"-format",
		"UDZO",
		output,
	)
	identity := os.Getenv("GOJE_CODESIGN_IDENTITY")
	if err != nil || identity == "" {
		return err
	}
	args := []string{"--force", "--sign", identity}
	if identity != "-" {
		args = append(args, "--timestamp") // Ad-hoc signatures have no timestamp authority.
	}
	return runTool(ctx, "codesign", append(args, output)...)
}

// runTool runs a fixed tool with its output shown.
func runTool(ctx context.Context, tool string, args ...string) error {
	cmd := exec.CommandContext(
		ctx,
		tool,
		args...) // #nosec G204 G702 -- A fixed tool and paths from the build output.
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}
