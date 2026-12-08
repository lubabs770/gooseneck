//go:build windows

package mpv

import (
	"net"
	"os/exec"
	"syscall"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// defaultSock: mpv on Windows serves IPC on a named pipe, not a socket file.
func defaultSock() string { return `\\.\pipe\gooseneck-mpv` }

// detach starts the child with no console window, in its own process group,
// so it survives the parent and a closed console doesn't take it down.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
}

func dial(sock string) (net.Conn, error) {
	t := 500 * time.Millisecond
	return winio.DialPipe(sock, &t)
}

// Detach starts cmd windowless and detached (exported for other background helpers).
func Detach(cmd *exec.Cmd) { detach(cmd) }
