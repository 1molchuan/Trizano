//go:build !linux && !darwin && !windows

package node

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func sampleHealth(string) *nodev1.NodeHealth {
	return &nodev1.NodeHealth{SampleTime: timestamppb.Now()}
}
