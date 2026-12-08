//go:build !darwin && !linux

package backup

// RunningMio cannot inspect the process list on this platform. Restore relies
// on the documented quit-Mio precondition instead.
func RunningMio() ([]string, bool) {
	return nil, false
}
