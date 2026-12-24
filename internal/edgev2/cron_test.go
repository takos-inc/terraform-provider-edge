package edgev2

import (
	"testing"
	"time"
)

func TestCronGrammarAndVixieUnionSemantics(t *testing.T) {
	t.Parallel()
	valid := []string{
		"* * * * *",
		"*/5 * * * *",
		"0 3 * * *",
		"15 4 1-15 JAN-JUN MON-FRI",
		"0,30 9-17/2 * 1,7 SUN,SAT",
		"59 23 31 12 6",
	}
	for _, expr := range valid {
		if !isEdgeCron(expr, nil) {
			t.Errorf("isEdgeCron(%q) = false, want true", expr)
		}
	}

	invalid := []string{
		"",
		"@daily",
		"* * * *",
		"* * * * * *",
		"0  3 * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * 32 * *",
		"* * * 13 *",
		"* * * * 7",
		"* * ? * *",
		"* * L * *",
		"* * * * MON#1",
		"5/2 * * * *",
		"10-5 * * * *",
		"1,1 * * * *",
		"*/0 * * * *",
		"* * * jan *",
		"* * * * sun",
	}
	for _, expr := range invalid {
		if isEdgeCron(expr, nil) {
			t.Errorf("isEdgeCron(%q) = true, want false", expr)
		}
	}

	// Vixie union semantics when both DOM and DOW are restricted:
	// 2026-12-22 is Tuesday (weekday 2), day 22.
	tue22 := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	if !isEdgeCron("30 10 1 * TUE", nil) {
		t.Fatal("invalid test setup")
	}
	if !isEdgeCron("30 10 1 * TUE", &tue22) {
		t.Error("expected Vixie union match on weekday TUE even though DOM is 1")
	}
	if !isEdgeCron("30 10 22 * FRI", &tue22) {
		t.Error("expected Vixie union match on DOM 22 even though DOW is FRI")
	}
	if isEdgeCron("30 10 1 * FRI", &tue22) {
		t.Error("unexpected match when neither DOM nor DOW matches")
	}
}
