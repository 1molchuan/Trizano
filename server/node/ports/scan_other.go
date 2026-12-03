//go:build !linux && !darwin && !windows

package ports

import "context"

func scanListeningPorts(_ context.Context) ([]rawPort, error) {
	return nil, nil
}
