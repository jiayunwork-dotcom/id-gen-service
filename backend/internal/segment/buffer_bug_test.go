package segment

import "testing"

func TestSegmentBuffer_RemainingIncludesCurrent(t *testing.T) {
	b := &SegmentBuffer{min: 1, max: 10, cur: 5}
	got := b.remaining()
	if got != 6 {
		t.Fatalf("remaining=%d, want 6", got)
	}
}

func TestSegmentBuffer_LastIDNotEmpty(t *testing.T) {
	b := &SegmentBuffer{min: 1, max: 10, cur: 10}
	if b.empty() {
		t.Fatal("cur==max should still have the last ID")
	}
}
