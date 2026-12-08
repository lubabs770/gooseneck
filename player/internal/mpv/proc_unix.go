//go:build !windows

package mpv

import (
	"net"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/lubabs770/gooseneck/player/internal/config"
)

func defaultSock() string { return filepath.Join(config.RuntimeDir(), "mpv.sock") }

// detach puts the child in its own session so it survives the parent (the TUI
// exiting, or a terminal closing).
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func dial(sock string) (net.Conn, error) { return dialTimeout("unix", sock) }

// Detach starts cmd in its own session (exported for other background helpers).
func Detach(cmd *exec.Cmd) { detach(cmd) }
