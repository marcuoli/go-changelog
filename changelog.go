// Package changelog prepares Markdown history and release notes from an authored
// changelog and independently verified release metadata.
package changelog

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type Tag struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

type Merge struct {
	PR       int       `json:"pr"`
	Commit   string    `json:"commit"`
	MergedAt time.Time `json:"merged_at"`
}

// ReleaseInput describes the release being built. The caller supplies all
// canonical tags from its documented baseline that are reachable from Head,
// and only reachable, published, non-draft tags in PublishedTags.
type ReleaseInput struct {
	Version       string   `json:"version"`
	Head          string   `json:"head"`
	TimeZone      string   `json:"time_zone"`
	Tags          []Tag    `json:"tags"`
	Merges        []Merge  `json:"merges"`
	PublishedTags []string `json:"published_tags"`
}

// Output contains UTF-8 Markdown with LF newlines. The caller may publish Notes
// and use History as both its package changelog and resolved maintained source.
type Output struct {
	History string `json:"history"`
	Notes   string `json:"notes"`
}

const timestampLayout = "2006-01-02 15:04:05"
const versionPattern = "(?:0|[1-9][0-9]*)\\.(?:0|[1-9][0-9]*)\\.(?:0|[1-9][0-9]*)\\+([0-9]{8})\\.([1-9][0-9]*)"

var (
	versionRE  = regexp.MustCompile("^" + versionPattern + "$")
	snapshotRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+-snapshot\+[0-9A-Za-z.-]+$`)
	commitRE   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func versionPR(version string) (int, error) {
	parts := versionRE.FindStringSubmatch(version)
	if parts == nil {
		return 0, fmt.Errorf("invalid canonical version %q", version)
	}
	if _, err := time.Parse("20060102", parts[1]); err != nil {
		return 0, fmt.Errorf("invalid calendar date in version %q", version)
	}
	return parsePR(parts[2])
}

func parsePR(text string) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("invalid PR number %q", text)
	}
	return n, nil
}

type boundary struct {
	index   int
	tag     string
	heading string
}

// RenderRelease replaces verified version headings in the maintained history and
// renders a release page ending immediately before the previous published tag.
func RenderRelease(source []byte, in ReleaseInput) (Output, error) {
	current, err := versionPR(in.Version)
	if err != nil {
		return Output{}, err
	}
	if !commitRE.MatchString(in.Head) {
		return Output{}, fmt.Errorf("build HEAD must be a full lowercase Git commit")
	}
	if in.TimeZone == "" || in.TimeZone == "Local" {
		return Output{}, fmt.Errorf("supply an explicit IANA time zone")
	}
	zone, err := time.LoadLocation(in.TimeZone)
	if err != nil {
		return Output{}, fmt.Errorf("time zone: %w", err)
	}
	doc, err := parse(source)
	if err != nil {
		return Output{}, err
	}
	tags, merges, published, err := indexMetadata(in)
	if err != nil {
		return Output{}, err
	}
	tag, ok := tags[current]
	if !ok || tag.Name != "v"+in.Version || tag.Commit != in.Head {
		return Output{}, fmt.Errorf("current tag v%s must resolve to build HEAD", in.Version)
	}
	if len(doc.sections) == 0 || doc.sections[0].pr != current {
		return Output{}, fmt.Errorf("PR #%d must be the first history section", current)
	}

	var boundaries []boundary
	for i, entry := range doc.sections {
		tag, ok := tags[entry.pr]
		if !ok {
			if entry.version != "" {
				return Output{}, fmt.Errorf("source version %s is missing a reachable tag", entry.version)
			}
			continue
		}
		heading, err := resolveHeading(entry, tag, merges[entry.pr], zone)
		if err != nil {
			return Output{}, err
		}
		boundaries = append(boundaries, boundary{index: i, tag: tag.Name, heading: heading})
		delete(tags, entry.pr)
	}
	for _, tag := range in.Tags {
		pr, _ := versionPR(tag.Name[1:]) // All tags were checked by indexMetadata.
		if _, missing := tags[pr]; missing {
			return Output{}, fmt.Errorf("tag %q is missing its PR #%d changelog section", tag.Name, pr)
		}
	}

	var notes []string
	include := true
	for i, b := range boundaries {
		doc.lines[doc.sections[b.index].line] = b.heading
		if i > 0 && published[b.tag] {
			include = false
		}
		if !include {
			continue
		}
		end := len(doc.sections)
		if i+1 < len(boundaries) {
			end = boundaries[i+1].index
		}
		notes = append(notes, b.heading, "")
		notes = appendSummaries(notes, doc.sections[b.index:end])
		notes = append(notes, "")
	}
	return Output{History: strings.Join(doc.lines, "\n"), Notes: strings.Join(notes, "\n")}, nil
}

func indexMetadata(in ReleaseInput) (map[int]Tag, map[int]Merge, map[string]bool, error) {
	tags := make(map[int]Tag, len(in.Tags))
	tagNames := make(map[string]bool, len(in.Tags))
	for _, tag := range in.Tags {
		if !strings.HasPrefix(tag.Name, "v") || !commitRE.MatchString(tag.Commit) {
			return nil, nil, nil, fmt.Errorf("invalid tag or commit for %q", tag.Name)
		}
		pr, err := versionPR(tag.Name[1:])
		if err != nil {
			return nil, nil, nil, err
		}
		if _, duplicate := tags[pr]; duplicate {
			return nil, nil, nil, fmt.Errorf("duplicate tag boundary for PR #%d", pr)
		}
		tags[pr] = tag
		tagNames[tag.Name] = true
	}
	merges := make(map[int]Merge, len(in.Merges))
	for _, merge := range in.Merges {
		if merge.PR < 1 || !commitRE.MatchString(merge.Commit) || merge.MergedAt.IsZero() {
			return nil, nil, nil, fmt.Errorf("invalid merge metadata for PR #%d", merge.PR)
		}
		if _, duplicate := merges[merge.PR]; duplicate {
			return nil, nil, nil, fmt.Errorf("duplicate merge metadata for PR #%d", merge.PR)
		}
		merges[merge.PR] = merge
	}
	published := make(map[string]bool, len(in.PublishedTags))
	for _, name := range in.PublishedTags {
		if !tagNames[name] || published[name] {
			return nil, nil, nil, fmt.Errorf("unknown or duplicate published tag %q", name)
		}
		published[name] = true
	}
	return tags, merges, published, nil
}

func resolveHeading(entry section, tag Tag, merge Merge, zone *time.Location) (string, error) {
	version := tag.Name[1:]
	if entry.version != "" && entry.version != version {
		return "", fmt.Errorf("source version %q differs from tag %q", entry.version, tag.Name)
	}
	if merge.PR == 0 {
		return "", fmt.Errorf("missing merge metadata for PR #%d", entry.pr)
	}
	if merge.Commit != tag.Commit {
		return "", fmt.Errorf("merge commit for PR #%d differs from tag %q", entry.pr, tag.Name)
	}
	stamp := merge.MergedAt.In(zone).Format(timestampLayout)
	short := tag.Commit[:7]
	if entry.timestamp != "" && entry.timestamp != "pending merge time" && entry.timestamp != stamp {
		return "", fmt.Errorf("source merge time for PR #%d differs from merge metadata", entry.pr)
	}
	if entry.commit != "" && entry.commit != "pending commit" && entry.commit != short {
		return "", fmt.Errorf("source commit for PR #%d differs from tag %q", entry.pr, tag.Name)
	}
	if strings.TrimSpace(entry.title) == "" {
		return "", fmt.Errorf("missing changelog title for PR #%d", entry.pr)
	}
	return fmt.Sprintf("## %s (%s - PR #%d [%s]: %s)", version, stamp, entry.pr, short, entry.title), nil
}

// RenderSnapshot renders the authored summaries without Git or forge metadata.
// sourceLabel is the changelog's Markdown inline-code label.
func RenderSnapshot(source []byte, version, sourceLabel string) (Output, error) {
	if !snapshotRE.MatchString(version) {
		return Output{}, fmt.Errorf("invalid snapshot version %q", version)
	}
	if sourceLabel == "" {
		sourceLabel = "CHANGELOG.md"
	}
	if strings.ContainsAny(sourceLabel, "\x60\r\n") {
		return Output{}, fmt.Errorf("invalid snapshot source label")
	}
	doc, err := parse(source)
	if err != nil {
		return Output{}, err
	}
	lines := []string{"## " + version, "", "Development snapshot. Changes are cumulative from \x60" + sourceLabel + "\x60.", ""}
	lines = appendSummaries(lines, doc.sections)
	text := strings.Join(append(lines, ""), "\n")
	return Output{History: text, Notes: text}, nil
}

func appendSummaries(lines []string, sections []section) []string {
	for _, entry := range sections {
		for _, summary := range entry.summaries {
			lines = append(lines, "- "+summary)
		}
	}
	return lines
}
