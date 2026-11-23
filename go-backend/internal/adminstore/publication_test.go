package adminstore

import "testing"

func TestComputeRevisionDigestCanonicalUTF8(t *testing.T) {
	t.Parallel()

	if got := ComputeRevisionDigest(nil); got != "" {
		t.Fatalf("empty pairs expected empty string sentinel, got %q", got)
	}
	if got := ComputeRevisionDigest([]ChunkRevisionPair{}); got != "" {
		t.Fatalf("zero-len slice expected empty string sentinel, got %q", got)
	}

	a := ComputeRevisionDigest([]ChunkRevisionPair{
		{ChunkID: "c-中", ContentRevision: 3},
		{ChunkID: "c-a", ContentRevision: 1},
		{ChunkID: "c-b", ContentRevision: 2},
	})
	b := ComputeRevisionDigest([]ChunkRevisionPair{
		{ChunkID: "c-b", ContentRevision: 2},
		{ChunkID: "c-a", ContentRevision: 1},
		{ChunkID: "c-中", ContentRevision: 3},
	})
	if a != b {
		t.Fatalf("expected byte-order canonical digest parity, got %s vs %s", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("expected 64-char sha256 hex digest, got %d (%q)", len(a), a)
	}
}
