package snowflake

import "testing"

func TestDecodeID_WorkerField(t *testing.T) {
	id := (int64(7) << TimestampShift) | (int64(3) << WorkerIDShift) | 5
	_, workerID, seq := DecodeID(id)
	if seq != 5 {
		t.Fatalf("seq=%d, want 5", seq)
	}
	if workerID != 3 {
		t.Fatalf("workerID=%d, want 3", workerID)
	}
}
