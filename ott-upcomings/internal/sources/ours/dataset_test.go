package ours

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Minimums from add-daily-release-sync task 2.5.
const (
	minEntries     = 40
	minPerPlatform = 5
)

var requiredPlatforms = []string{"netflix", "prime-video", "jiohotstar", "sonyliv", "zee5"}

// TestShippedDataset is the CI gate for internal/sources/ours/dataset.json.
func TestShippedDataset(t *testing.T) {
	data := Shipped()
	perPlatform, problems, err := ValidateDataset(data)
	if err != nil {
		t.Fatalf("dataset.json does not parse: %v", err)
	}
	for _, p := range problems {
		t.Errorf("%s: %s", p.Entry, p.Reason)
	}
	total := 0
	for _, n := range perPlatform {
		total += n
	}
	if total < minEntries {
		t.Errorf("dataset has %d valid entries, want at least %d", total, minEntries)
	}
	for _, p := range requiredPlatforms {
		if perPlatform[p] < minPerPlatform {
			t.Errorf("platform %s has %d entries, want at least %d", p, perPlatform[p], minPerPlatform)
		}
	}

	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for i, e := range raw {
		if s, _ := e["curated_at"].(string); s == "" {
			t.Errorf("entry %d (%v) has no curated_at", i, e["name"])
		}
		if s, _ := e["reference_url"].(string); !strings.HasPrefix(s, "https://") {
			t.Errorf("entry %d (%v) has no https reference_url", i, e["name"])
		}
	}
}

func TestDatasetDuplicatesAreRejected(t *testing.T) {
	var raw []json.RawMessage
	if err := json.Unmarshal(Shipped(), &raw); err != nil || len(raw) == 0 {
		t.Fatalf("dataset: %v", err)
	}
	dup, err := json.Marshal(append(raw, raw[0]))
	if err != nil {
		t.Fatal(err)
	}
	_, problems, err := ValidateDataset(dup)
	if err != nil || len(problems) != 1 || problems[0].Reason != "duplicate title and platform" {
		t.Fatalf("problems = %v err = %v", problems, err)
	}
}

// The sample overrides file documented in docs/curation.md must itself be valid.
func TestOverridesExampleIsValid(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "overrides.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	entries, problems, err := parseLayer(data, "overrides")
	if err != nil || len(problems) != 0 || len(entries) == 0 {
		t.Fatalf("entries=%d problems=%v err=%v", len(entries), problems, err)
	}
}
