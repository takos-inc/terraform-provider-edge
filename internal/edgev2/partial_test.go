package edgev2

import (
	"strings"
	"testing"
)

func TestValidatePartialSpecToleratesUnknownsAndRejectsKnownErrors(t *testing.T) {
	t.Parallel()
	unknownRef := map[string]any{"resourceUid": Unknown}
	digest := strings.Repeat("e", 64)

	// Worker with unknown binding UIDs and unknown manifest URL passes.
	if err := ValidatePartialSpec(WorkerURL, map[string]any{
		"compatibilityDate":  "2026-12-01",
		"compatibilityFlags": []any{"nodejs_compat", "enable_request_signal"},
		"code":               map[string]any{"manifest": map[string]any{"url": Unknown, "sha256": digest}},
		"assets": map[string]any{
			"manifest":         map[string]any{"url": "https://cdn.example.com/a.json", "sha256": Unknown},
			"binding":          "ASSETS",
			"runWorkerFirst":   true,
			"htmlHandling":     "auto-trailing-slash",
			"notFoundHandling": "single-page-application",
		},
		"vars":            map[string]any{"API_URL": Unknown},
		"requiredSecrets": []any{"API_KEY"},
		"bindings": map[string]any{
			"sqlite":       map[string]any{"DB": unknownRef},
			"actors":       map[string]any{"ROOMS": unknownRef},
			"actorClients": map[string]any{"PEER_ROOMS": unknownRef},
			"services":     map[string]any{"BACKEND": unknownRef},
		},
	}); err != nil {
		t.Fatalf("ValidatePartialSpec(Worker) rejected valid partial spec: %v", err)
	}

	// Worker with unknown refs still catches duplicate binding names.
	if err := ValidatePartialSpec(WorkerURL, map[string]any{
		"compatibilityDate": "2026-12-01",
		"code":              map[string]any{"manifest": Unknown},
		"bindings": map[string]any{
			"sqlite": map[string]any{"DUP": unknownRef},
			"kv":     map[string]any{"DUP": unknownRef},
		},
	}); err == nil {
		t.Fatal("ValidatePartialSpec(Worker) accepted duplicate binding names")
	}

	// Worker with explicit null code must be rejected by ValidatePartialSpec.
	if err := ValidatePartialSpec(WorkerURL, map[string]any{
		"compatibilityDate": "2026-12-01",
		"code":              nil,
		"assets":            map[string]any{"manifest": map[string]any{"url": Unknown, "sha256": digest}, "runWorkerFirst": true},
	}); err == nil {
		t.Fatal("ValidatePartialSpec(Worker) accepted explicit null code")
	}

	// QueueConsumer with unknown queue & DLQ passes, but equal known UIDs fail.
	if err := ValidatePartialSpec(QueueConsumerURL, map[string]any{
		"queue":           unknownRef,
		"worker":          unknownRef,
		"deadLetterQueue": unknownRef,
		"maxBatchSize":    20,
	}); err != nil {
		t.Fatalf("ValidatePartialSpec(QueueConsumer) rejected unknown refs: %v", err)
	}
	if err := ValidatePartialSpec(QueueConsumerURL, map[string]any{
		"queue":           map[string]any{"resourceUid": "q-1"},
		"worker":          unknownRef,
		"deadLetterQueue": map[string]any{"resourceUid": "q-1"},
	}); err == nil {
		t.Fatal("ValidatePartialSpec(QueueConsumer) accepted self-DLQ")
	}

	// CustomDomain with unknown target validates hostname eagerly.
	if err := ValidatePartialSpec(CustomDomainURL, map[string]any{
		"hostname": "api.example.com",
		"target":   unknownRef,
	}); err != nil {
		t.Fatalf("ValidatePartialSpec(CustomDomain) rejected valid hostname: %v", err)
	}
	if err := ValidatePartialSpec(CustomDomainURL, map[string]any{
		"hostname": "bad.local",
		"target":   unknownRef,
	}); err == nil {
		t.Fatal("ValidatePartialSpec(CustomDomain) accepted .local hostname")
	}

	// SQLiteMigration with unknown database validates manifest sha256 eagerly.
	if err := ValidatePartialSpec(SQLiteMigrationURL, map[string]any{
		"database": unknownRef,
		"manifest": map[string]any{"url": "https://cdn.example.com/m.json", "sha256": "not-hex"},
	}); err == nil {
		t.Fatal("ValidatePartialSpec(SQLiteMigration) accepted invalid sha256")
	}
}
