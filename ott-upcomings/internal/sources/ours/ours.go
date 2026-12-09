// Package ours is the curated source: real, announced India OTT releases
// shipped with the app (layer 1, embedded dataset.json) plus an optional local
// overrides file read at runtime (layer 2). It needs no network or keys.
package ours

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"ott-tracker/internal/sources"
)

// MaxLayerBytes caps each layer (design decision 4).
const MaxLayerBytes = 1 << 20

// DefaultOverridesPath is used when OVERRIDES_PATH is unset.
const DefaultOverridesPath = "data/overrides.json"

// OldAfter is when a curated entry counts as due for review.
const OldAfter = 60 * 24 * time.Hour

//go:embed dataset.json
var shipped []byte

// Adapter reads both layers.
type Adapter struct {
	dataset       []byte
	overridesPath string
	now           func() time.Time
}

// New returns the adapter for the shipped dataset and the overrides file at path
// (DefaultOverridesPath when empty).
func New(overridesPath string) *Adapter {
	if overridesPath == "" {
		overridesPath = DefaultOverridesPath
	}
	return &Adapter{dataset: shipped, overridesPath: overridesPath, now: time.Now}
}

// Name implements sources.Source.
func (a *Adapter) Name() string { return sources.Ours }

// ErrDatasetInvalid means the shipped dataset couldn't be read; the source failed.
var ErrDatasetInvalid = errors.New("ours: shipped dataset is invalid")

// Fetch implements sources.Source.
func (a *Adapter) Fetch(_ context.Context, w sources.Window) (sources.Batch, error) {
	b := sources.Batch{Source: sources.Ours, Complete: true}
	now := a.now()
	if len(a.dataset) > MaxLayerBytes {
		return b, ErrDatasetInvalid
	}
	base, skipped, err := parseLayer(a.dataset, "dataset")
	if err != nil {
		return b, ErrDatasetInvalid
	}
	b.Skipped = append(b.Skipped, skipped...)

	overrides, skipped, err := a.readOverrides()
	b.Skipped = append(b.Skipped, skipped...)
	if err != nil {
		// An unreadable overrides file must not make its earlier records stale.
		b.Complete = false
		b.Skipped = append(b.Skipped, sources.Skip{Entry: "overrides", Reason: err.Error()})
	}

	merged := map[string]entry{}
	for _, e := range base {
		merged[e.key()] = e
	}
	for _, e := range overrides {
		merged[e.key()] = e // layer 2 replaces layer 1 for the same title and platform
	}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	titles := map[string]bool{}
	for _, k := range keys {
		e := merged[k]
		if e.curatedAt != nil && now.Sub(*e.curatedAt) > OldAfter {
			b.OldCurated++
		}
		if !e.inWindow(w) {
			continue
		}
		if !titles[e.TitleKey] {
			titles[e.TitleKey] = true
			b.Titles = append(b.Titles, e.title())
		}
		b.Releases = append(b.Releases, e.release())
	}
	return b, nil
}

// readOverrides returns the layer-2 entries; a missing file means none.
func (a *Adapter) readOverrides() ([]entry, []sources.Skip, error) {
	f, err := os.Open(filepath.Clean(a.overridesPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, errors.New("overrides file can't be opened")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxLayerBytes+1))
	if err != nil {
		return nil, nil, errors.New("overrides file can't be read")
	}
	if len(data) > MaxLayerBytes {
		return nil, nil, fmt.Errorf("overrides file is larger than %d bytes", MaxLayerBytes)
	}
	entries, skipped, err := parseLayer(data, "overrides")
	if err != nil {
		return nil, skipped, errors.New("overrides file is not a JSON array")
	}
	return entries, skipped, nil
}

// parseLayer validates every entry; invalid entries are skipped and reported.
// A duplicate (title, platform) within one layer keeps the first entry.
func parseLayer(data []byte, layer string) ([]entry, []sources.Skip, error) {
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		return nil, nil, err
	}
	var (
		out     []entry
		skipped []sources.Skip
		seen    = map[string]bool{}
	)
	for i, r := range raws {
		label := fmt.Sprintf("%s[%d]", layer, i)
		e, err := validate(r)
		if err != nil {
			skipped = append(skipped, sources.Skip{Entry: label, Reason: err.Error()})
			continue
		}
		if seen[e.key()] {
			skipped = append(skipped, sources.Skip{Entry: label, Reason: "duplicate title and platform"})
			continue
		}
		seen[e.key()] = true
		out = append(out, e)
	}
	return out, skipped, nil
}

// ValidateDataset checks a dataset file the way CI does: it must parse, and
// every entry must be valid and unique. It returns the valid entries' keys.
func ValidateDataset(data []byte) (perPlatform map[string]int, problems []sources.Skip, err error) {
	if len(data) > MaxLayerBytes {
		return nil, nil, fmt.Errorf("dataset is larger than %d bytes", MaxLayerBytes)
	}
	entries, skipped, err := parseLayer(data, "dataset")
	if err != nil {
		return nil, nil, err
	}
	perPlatform = map[string]int{}
	for _, e := range entries {
		perPlatform[e.Platform]++
	}
	return perPlatform, skipped, nil
}

// Shipped returns the embedded dataset bytes.
func Shipped() []byte { return shipped }
