package adminstore

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestAuditRedactorCloneWithSecretsConcurrency(t *testing.T) {
	shared := NewAuditRedactor()
	shared.RegisterSecret("base-singleton-secret-001")

	const workers = 16
	const iters = 80
	sharedModelKey := "sk-shared-concurrent-key-9988"

	var wg sync.WaitGroup
	wg.Add(workers)
	for g := 0; g < workers; g++ {
		workerID := g
		go func() {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				ephemeralSecret := fmt.Sprintf("sk-worker-%d-iter-%d-secret", workerID, i)
				reqRedactor := shared.CloneWithSecrets(sharedModelKey, ephemeralSecret)
				payload := fmt.Sprintf("probe fail bearer %s key=%s base=%s", sharedModelKey, ephemeralSecret, "base-singleton-secret-001")
				scrubbed := reqRedactor.RedactText(payload, false)
				if strings.Contains(scrubbed, sharedModelKey) || strings.Contains(scrubbed, ephemeralSecret) || strings.Contains(scrubbed, "base-singleton-secret-001") {
					t.Errorf("ephemeral redactor failed to scrub secrets: %s", scrubbed)
					return
				}
				details := reqRedactor.RedactDetails(map[string]interface{}{
					"api_key": sharedModelKey,
					"msg":     "err " + ephemeralSecret,
				})
				if details["api_key"] != redactedTokenValue {
					t.Errorf("expected api_key redacted, got %v", details["api_key"])
					return
				}
				if strings.Contains(fmt.Sprint(details["msg"]), ephemeralSecret) {
					t.Errorf("ephemeral secret leaked into details msg: %v", details["msg"])
					return
				}
			}
		}()
	}
	wg.Wait()

	// Shared singleton must retain baseline secret without accumulating ephemeral secrets
	sharedAfter := shared.snapshotSecrets()
	for _, item := range sharedAfter {
		if strings.Contains(item, "sk-worker-") || item == sharedModelKey {
			t.Fatalf("shared redactor mutated by CloneWithSecrets: %v", item)
		}
	}
	var nilClient *Client
	nilRedactor := nilClient.NewRequestRedactor("sk-nil-client-key-42")
	if out := nilRedactor.RedactText("failed using sk-nil-client-key-42", false); strings.Contains(out, "sk-nil-client-key-42") {
		t.Fatalf("nilClient.NewRequestRedactor failed to redact: %s", out)
	}
}
