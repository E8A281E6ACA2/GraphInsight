package adminstore

import (
	"testing"
	"time"
)

func TestComputeGenerationRequestFingerprintAndIdempotencyNorm(t *testing.T) {
	t.Parallel()
	if NormalizeGenerationIdempotencyKey("   ") != nil {
		t.Fatal("expected blank idempotency key normalized to nil")
	}
	if got := NormalizeGenerationIdempotencyKey("  key-1 "); got == nil || *got != "key-1" {
		t.Fatalf("unexpected normalized key: %+v", got)
	}
	fp1 := ComputeGenerationRequestFingerprint("kb-1", "Q?", 5, "balanced", nil)
	fp2 := ComputeGenerationRequestFingerprint("kb-1", "Q?", 5, "balanced", []map[string]interface{}{})
	if fp1 != fp2 || len(fp1) != 64 {
		t.Fatalf("expected deterministic 64-hex fingerprint, got %s vs %s", fp1, fp2)
	}
	fpHTML := ComputeGenerationRequestFingerprint("kb-1", "a < b & c > d", 5, "balanced", nil)
	const wantPyHTML = "ee34659d3b63bfa7463dece06fc213c38470b67a5775c464a182d1f65386e093"
	if fpHTML != wantPyHTML {
		t.Fatalf("expected Python-matching unescaped HTML fingerprint %s, got %s", wantPyHTML, fpHTML)
	}
}

func TestSenderPermitInclusiveDeadlineCutoff(t *testing.T) {
	t.Parallel()
	p := IssueSenderPermit(1, 2, "gen-1", 3, 5*time.Second, "dig-1")
	if err := p.Check(p.Deadline.Add(-time.Millisecond)); err != nil {
		t.Fatalf("expected valid just before deadline, got %v", err)
	}
	if err := p.Check(p.Deadline); err != ErrSenderPermitExpired {
		t.Fatalf("expected ErrSenderPermitExpired at now == deadline, got %v", err)
	}
	if err := p.Check(p.Deadline.Add(time.Second)); err != ErrSenderPermitExpired {
		t.Fatalf("expected ErrSenderPermitExpired after deadline, got %v", err)
	}
}
