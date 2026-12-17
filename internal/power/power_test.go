package power

import "testing"

func TestKeepAwakeOffWhenInactive(t *testing.T) {
	if err := KeepAwake(false); err != nil {
		t.Fatalf("KeepAwake(false) error = %v", err)
	}
}
