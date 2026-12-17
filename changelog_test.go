package changelog

import (
	"strings"
	"testing"
	"time"
)

const sample = `# Changelog

Project history with accented text: migração.

## 1.1.0+20261216.14 (pending merge time - PR #14 [pending commit]: feat: extend reports)

- **#12:** Keep exact counters.

Tracking: see the original issue and linked notes.

## 1.0.0+20261214.13 (pending merge time - PR #13 [pending commit]: fix: retain locale)

- Keep **Markdown** in one
  physical summary line.

## 1.0.0+20261211.11 (2026-12-11 10:00:00 - PR #11 [3333333]: build: first release)

- No user-facing changes.

### 2026-12-10 - Local save: initial work

- Preserve baseline work.

## Entry format for future merges

Example pending merge time [pending commit].
`

func sampleInput() ReleaseInput {
	a, b, c := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("3", 40)
	return ReleaseInput{
		Version: "1.1.0+20261216.14", Head: a, TimeZone: "America/Sao_Paulo",
		// Metadata may arrive in any order. The maintained source orders sections.
		Tags: []Tag{
			{"v1.0.0+20261211.11", c}, {"v1.1.0+20261216.14", a}, {"v1.0.0+20261214.13", b},
		},
		Merges: []Merge{
			{13, b, time.Date(2026, 12, 14, 16, 23, 11, 0, time.FixedZone("fixture", 3600))},
			{11, c, time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)},
			{14, a, time.Date(2026, 12, 16, 1, 45, 7, 0, time.UTC)},
		},
		PublishedTags: []string{"v1.0.0+20261211.11", "v1.1.0+20261216.14"},
	}
}

func TestRenderReleasePreservesHistoryAndSelectsRange(t *testing.T) {
	const newHead = "## 1.1.0+20261216.14 (2026-12-15 22:45:07 - PR #14 [1111111]: feat: extend reports)"
	const intervening = "## 1.0.0+20261214.13 (2026-12-14 12:23:11 - PR #13 [2222222]: fix: retain locale)"
	wantHistory := strings.Replace(sample, "## 1.1.0+20261216.14 (pending merge time - PR #14 [pending commit]: feat: extend reports)", newHead, 1)
	wantHistory = strings.Replace(wantHistory, "## 1.0.0+20261214.13 (pending merge time - PR #13 [pending commit]: fix: retain locale)", intervening, 1)
	wantNotes := newHead + "\n\n- **#12:** Keep exact counters.\n\n" +
		intervening + "\n\n- Keep **Markdown** in one physical summary line.\n"
	source := "\ufeff" + strings.ReplaceAll(sample, "\n", "\r\n")
	got, err := RenderRelease([]byte(source), sampleInput())
	if err != nil {
		t.Fatal(err)
	}
	if got.History != wantHistory || got.Notes != wantNotes {
		t.Fatalf("unexpected history or notes\nhistory:\n%s\nnotes:\n%s", got.History, got.Notes)
	}
	again, err := RenderRelease([]byte(got.History), sampleInput())
	if err != nil || again != got {
		t.Fatalf("rebuild of resolved history differs: %v", err)
	}
}

func TestFirstReleaseIncludesDocumentedBaseline(t *testing.T) {
	in := sampleInput()
	in.PublishedTags = nil
	got, err := RenderRelease([]byte(sample), in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.Notes, "- No user-facing changes.\n- Preserve baseline work.\n") ||
		strings.Contains(got.Notes, templateHeading) {
		t.Fatalf("incorrect first release notes:\n%s", got.Notes)
	}
}

func TestResolveLegacyPRHeading(t *testing.T) {
	source := strings.Replace(sample,
		"## 1.0.0+20261214.13 (pending merge time - PR #13 [pending commit]: fix: retain locale)",
		"### 2026-12-14 - PR #13: fix: retain locale", 1)
	got, err := RenderRelease([]byte(source), sampleInput())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.History, "## 1.0.0+20261214.13 (2026-12-14 12:23:11 - PR #13 [2222222]: fix: retain locale)") {
		t.Fatalf("legacy PR not resolved:\n%s", got.History)
	}
}

func TestRejectIncompleteOrContradictoryInputs(t *testing.T) {
	tests := []struct {
		name, contains string
		edit           func(*string, *ReleaseInput)
	}{
		{"wrong head", "must resolve", func(_ *string, in *ReleaseInput) { in.Head = strings.Repeat("4", 40) }},
		{"absent tag", "missing a reachable tag", func(_ *string, in *ReleaseInput) { in.Tags = in.Tags[:2] }},
		{"duplicate tag", "duplicate tag boundary", func(_ *string, in *ReleaseInput) { in.Tags = append(in.Tags, in.Tags[0]) }},
		{"missing merge", "missing merge metadata", func(_ *string, in *ReleaseInput) { in.Merges = in.Merges[1:] }},
		{"wrong merge", "merge commit", func(_ *string, in *ReleaseInput) { in.Merges[0].Commit = in.Head }},
		{"unknown prior release", "unknown or duplicate published tag", func(_ *string, in *ReleaseInput) { in.PublishedTags = []string{"v1.0.0+20261209.9"} }},
		{"existing commit mismatch", "source commit", func(s *string, _ *ReleaseInput) { *s = strings.Replace(*s, "[3333333]", "[4444444]", 1) }},
		{"existing time mismatch", "source merge time", func(s *string, _ *ReleaseInput) { *s = strings.Replace(*s, "10:00:00", "10:00:01", 1) }},
		{"no template", "missing", func(s *string, _ *ReleaseInput) { *s = strings.Split(*s, templateHeading)[0] }},
		{"unknown heading", "unsupported changelog heading", func(s *string, _ *ReleaseInput) {
			*s = strings.Replace(*s, "- **#12:** Keep exact counters.", "## Unknown section", 1)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source, in := sample, sampleInput()
			test.edit(&source, &in)
			got, err := RenderRelease([]byte(source), in)
			if err == nil || !strings.Contains(err.Error(), test.contains) || got != (Output{}) {
				t.Fatalf("got %q / %q, %v; want no output and error containing %q", got.History, got.Notes, err, test.contains)
			}
		})
	}
}

func TestSnapshotUsesAuthoredSummariesOffline(t *testing.T) {
	got, err := RenderSnapshot([]byte(sample), "1.1.0-snapshot+20261216.14", "docs/CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	want := "## 1.1.0-snapshot+20261216.14\n\nDevelopment snapshot. Changes are cumulative from \x60docs/CHANGELOG.md\x60.\n\n" +
		"- **#12:** Keep exact counters.\n- Keep **Markdown** in one physical summary line.\n- No user-facing changes.\n- Preserve baseline work.\n"
	if got.History != want || got.Notes != want {
		t.Fatalf("unexpected snapshot: %q", got)
	}
}
