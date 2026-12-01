package httpserver

import (
	"context"
	"debug/buildinfo"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Older macOS Mio CLIs have no identity endpoint. Check the listener's executable
// and open database locally. A process name or a 401 alone identifies neither.
func legacyMioListener(ctx context.Context, addr, dbPath string) bool {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || ap.Addr().String() != "127.0.0.1" || runtime.GOOS != "darwin" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	const lsof = "/usr/sbin/lsof"
	pids, err := exec.CommandContext(ctx, lsof, "-nP", "-t", "-a", "-i4TCP@"+addr, "-sTCP:LISTEN").Output()
	if err != nil {
		return false
	}
	pid := strings.TrimSpace(string(pids))
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 {
		return false
	}
	comm, err := exec.CommandContext(ctx, "/bin/ps", "-ww", "-p", pid, "-o", "comm=").Output()
	if err != nil {
		return false
	}
	info, err := buildinfo.ReadFile(strings.TrimSpace(string(comm)))
	if err != nil || info.Path != "github.com/curiselven/mio-money/cmd/mio" {
		return false
	}
	// -a intersects all three selectors (PID, current user, open DB).
	cmd := exec.CommandContext(ctx, lsof, "-nP", "-t", "-a", "-p", pid, "-u", strconv.Itoa(os.Getuid()), "--", dbPath)
	return cmd.Run() == nil
}
