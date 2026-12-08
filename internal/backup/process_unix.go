//go:build darwin || linux

package backup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// psOutput is a variable so tests can feed a fixture process list.
var psOutput = func() ([]byte, error) {
	return exec.Command("ps", "-axo", "pid=,comm=").Output()
}

// RunningMio lists Mio processes other than the current one. The boolean is
// false when the platform process list is unavailable; callers then rely on the
// documented quit-Mio precondition.
func RunningMio() ([]string, bool) {
	out, err := psOutput()
	if err != nil {
		return nil, false
	}
	return parseProcesses(out, os.Getpid()), true
}

func parseProcesses(out []byte, self int) []string {
	mioNames := map[string]bool{"Mio": true, "mio": true, "mio-desktop": true}
	found := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pidText, command, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(pidText)
		if err != nil || pid == self {
			continue
		}
		name := filepath.Base(strings.TrimSpace(command))
		if mioNames[name] {
			found = append(found, fmt.Sprintf("%d %s", pid, name))
		}
	}
	return found
}
