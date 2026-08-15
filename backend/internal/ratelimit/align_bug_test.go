package ratelimit

import "testing"

func TestAlignBucket_UsesHundredMs(t *testing.T) {
	got := alignBucket(1150)
	if got != 1100 {
		t.Fatalf("alignBucket(1150)=%d, want 1100", got)
	}
}
