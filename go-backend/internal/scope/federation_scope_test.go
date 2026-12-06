package scope

import "testing"

func TestResolveFederatedKBScope(t *testing.T) {
	t.Parallel()

	// Normal KB cannot widen scope via source_kb_ids
	if _, err := ResolveFederatedKBScope("standard", "kb_a", []string{"kb_b"}, []string{"kb_a", "kb_b"}); err == nil || err.Code != CodeCrossScope {
		t.Fatalf("expected KB_CROSS_SCOPE for standard kb with source_kb_ids, got %+v", err)
	}

	// Normal KB without source_kb_ids succeeds when authorized
	got, err := ResolveFederatedKBScope("standard", "kb_a", nil, []string{"kb_a"})
	if err != nil || len(got) != 1 || got[0] != "kb_a" {
		t.Fatalf("expected [kb_a], got %v err=%v", got, err)
	}

	// Bridge KB requires authorization on bridge + ALL source KBs
	if _, err := ResolveFederatedKBScope("federation_bridge", "kb_bridge", []string{"kb_a", "kb_b"}, []string{"kb_bridge", "kb_a"}); err == nil || err.Code != CodeAccessDenied {
		t.Fatalf("expected KB_ACCESS_DENIED when missing source_kb grant, got %+v", err)
	}

	// Bridge KB with full grants includes bridge + all sources
	fed, err := ResolveFederatedKBScope("federation_bridge", "kb_bridge", []string{"kb_a", "kb_b"}, []string{"kb_bridge", "kb_a", "kb_b"})
	if err != nil || len(fed) != 3 {
		t.Fatalf("expected 3 scoped KBs for federation_bridge, got %v err=%v", fed, err)
	}
}
