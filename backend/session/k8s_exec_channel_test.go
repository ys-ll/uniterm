package session

import (
	"encoding/json"
	"testing"
)

func TestK8sExecResizeFrame(t *testing.T) {
	// Check the wire IDs independently of the encoder's constants.
	if execChError != 3 {
		t.Errorf("error channel = %d, want 3", execChError)
	}
	frame, err := encodeResize(132, 43)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) == 0 || frame[0] != 4 {
		t.Fatalf("expected resize on channel 4, got %q", frame)
	}
	var size map[string]int
	if err := json.Unmarshal(frame[1:], &size); err != nil {
		t.Fatal(err)
	}
	if size["Width"] != 132 || size["Height"] != 43 {
		t.Fatalf("unexpected terminal size: %v", size)
	}
}
