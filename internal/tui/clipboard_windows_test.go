package tui

import (
	"context"
	"encoding/base64"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWindowsClipboardText(t *testing.T) {
	// Capture the exact argument passed to Set-Clipboard without changing the
	// user's clipboard. Base64 keeps stdout independent of the console encoding.
	const capture = `function Set-Clipboard { param([string]$Value) [Console]::Write([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Value))) }; `
	for _, value := range []string{
		"git@example.com:team/repo.git",
		"ssh://git@example.com/café/project🚀.git",
		"git@example.com:repo'$(throw 'must not execute');.git",
	} {
		t.Run(value, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", capture+windowsClipboardScript)
			cmd.Stdin = strings.NewReader(value)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("PowerShell: %v: %s", err, output)
			}
			got, err := base64.StdEncoding.DecodeString(string(output))
			if err != nil {
				t.Fatalf("decode captured text: %v: %q", err, output)
			}
			if string(got) != value {
				t.Fatalf("clipboard text = %q, want %q", got, value)
			}
		})
	}
}
