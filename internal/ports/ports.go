package ports

import (
	"errors"
	"fmt"
	"net"

	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/config"
)

const (
	// MinPort is the first loopback SSH port allocated by rexctl.
	MinPort = 2222
	// MaxPort is the last loopback SSH port allocated by rexctl.
	MaxPort = 2299
)

// ErrPortExhausted is returned when all ports in 2222-2299 are unavailable.
var ErrPortExhausted = errors.New("port pool (2222-2299) exhausted")

// AvailabilityChecker reports whether 127.0.0.1:<port> can be bound.
type AvailabilityChecker func(port int) bool

// DefaultChecker attempts to listen on 127.0.0.1:<port> and immediately closes.
func DefaultChecker(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// Allocate returns a deterministic loopback port in [2222, 2299] for wsName.
// If wsName already has a registered port and isRunning is true (or the port is free),
// that port is reused.
func Allocate(reg *config.Registry, wsName string, isRunning bool, isFree AvailabilityChecker) (int, error) {
	if isFree == nil {
		isFree = DefaultChecker
	}

	usedByOthers := make(map[int]bool)
	var existingPort int
	if reg != nil {
		for name, ws := range reg.Workspaces {
			if ws == nil || ws.SSHPort == 0 {
				continue
			}
			if name == wsName {
				existingPort = ws.SSHPort
			} else {
				usedByOthers[ws.SSHPort] = true
			}
		}
	}

	if existingPort >= MinPort && existingPort <= MaxPort && !usedByOthers[existingPort] {
		if isRunning || isFree(existingPort) {
			return existingPort, nil
		}
	}

	for p := MinPort; p <= MaxPort; p++ {
		if usedByOthers[p] {
			continue
		}
		if isFree(p) {
			return p, nil
		}
	}

	return 0, ErrPortExhausted
}
