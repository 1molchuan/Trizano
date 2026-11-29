package node

import (
	"testing"

	"connectrpc.com/connect/v2"
)

func TestLimit(t *testing.T) {
	if n, err := limit(0, 50); n != 50 || err != nil {
		t.Errorf("limit 0: %d, %v", n, err)
	}
	if n, err := limit(7, 50); n != 7 || err != nil {
		t.Errorf("limit 7: %d, %v", n, err)
	}
	if _, err := limit(-1, 50); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("limit -1: %v", err)
	}
}
