//go:build !darwin && !linux && !windows

package power

// Supported tells whether this system can keep the computer awake.
const Supported = false

// KeepAwake is not supported on this system.
func KeepAwake() (Release, error) { return nil, ErrUnsupported }

// TurnScreenOff is not supported on this system.
func TurnScreenOff() error { return ErrUnsupported }

// LockScreen is not supported on this system.
func LockScreen() error { return ErrUnsupported }

// Sleep is not supported on this system.
func Sleep() error { return ErrUnsupported }
