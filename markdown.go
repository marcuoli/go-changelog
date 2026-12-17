package changelog

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const templateHeading = "## Entry format for future merges"
const headingTime = "[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}"

var (
	canonicalRE = regexp.MustCompile("^## (\\d+\\.\\d+\\.\\d+\\+\\d{8}\\.[1-9][0-9]*) \\((pending merge time|" + headingTime + ") - PR #([1-9][0-9]*)(?: \\[([0-9a-f]{7}|pending commit)\\])?: (.+)\\)$")
	legacyTagRE = regexp.MustCompile(`^## (\d+\.\d+\.\d+\+\d{8}\.[1-9][0-9]*) \(PR #([1-9][0-9]*)(?: .+)?\)$`)
	legacyPRRE  = regexp.MustCompile(`^#{2,3} \d{4}-\d{2}-\d{2} - PR #([1-9][0-9]*): (.+)$`)
	localRE     = regexp.MustCompile(`^#{2,3} \d{4}-\d{2}-\d{2} - Local[^:]*: .+$`)
	metadataRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} - PR #([1-9][0-9]*): (.+)$`)
	wrappedRE   = regexp.MustCompile(`^[ \t]{2,}(\S.*)$`)
)

type section struct {
	line                       int
	pr                         int // Zero denotes a local, untagged entry.
	version, timestamp, commit string
	title                      string
	summaries                  []string
}

type document struct {
	lines    []string
	sections []section
}

func parse(source []byte) (document, error) {
	if !utf8.Valid(source) {
		return document{}, fmt.Errorf("changelog must be UTF-8")
	}
	text := strings.TrimPrefix(string(source), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	doc := document{lines: strings.Split(text, "\n")}
	seen := make(map[int]bool)
	hasTemplate := false
	bullet := -1
	for i, line := range doc.lines {
		if line == templateHeading {
			hasTemplate = true
			break
		}
		entry, ok, err := parseHeading(i, line)
		if err != nil {
			return document{}, fmt.Errorf("line %d: %w", i+1, err)
		}
		if ok {
			if entry.pr != 0 && seen[entry.pr] {
				return document{}, fmt.Errorf("duplicate changelog PR #%d", entry.pr)
			}
			seen[entry.pr] = true
			doc.sections = append(doc.sections, entry)
			bullet = -1
			continue
		}
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			return document{}, fmt.Errorf("unsupported changelog heading on line %d: %q", i+1, line)
		}
		if len(doc.sections) == 0 {
			continue // Preserve the document introduction verbatim.
		}
		current := &doc.sections[len(doc.sections)-1]
		if meta := metadataRE.FindStringSubmatch(line); meta != nil && current.pr != 0 {
			pr, err := parsePR(meta[1])
			if err != nil || pr != current.pr {
				return document{}, fmt.Errorf("metadata PR differs from heading on line %d", i+1)
			}
			if current.title != "" && current.title != meta[2] {
				return document{}, fmt.Errorf("metadata title differs from heading on line %d", i+1)
			}
			current.title = meta[2]
			bullet = -1
			continue
		}
		if summary, ok := strings.CutPrefix(line, "- "); ok && strings.TrimSpace(summary) != "" {
			current.summaries = append(current.summaries, summary)
			bullet = len(current.summaries) - 1
			continue
		}
		if match := wrappedRE.FindStringSubmatch(line); bullet >= 0 && match != nil {
			current.summaries[bullet] += " " + match[1]
			continue
		}
		// Existing changelogs may place tracking notes or links in a section.
		// Keep those lines in full history. Summaries use the authored bullets.
		bullet = -1
	}
	if !hasTemplate {
		return document{}, fmt.Errorf("missing %q boundary", templateHeading)
	}
	if len(doc.sections) == 0 {
		return document{}, fmt.Errorf("changelog has no entries")
	}
	for _, entry := range doc.sections {
		if len(entry.summaries) == 0 {
			return document{}, fmt.Errorf("heading on line %d has no summary bullets", entry.line+1)
		}
	}
	return doc, nil
}

func parseHeading(index int, line string) (section, bool, error) {
	entry := section{line: index}
	var number string
	switch {
	case canonicalRE.MatchString(line):
		parts := canonicalRE.FindStringSubmatch(line)
		entry.version, entry.timestamp, number, entry.commit, entry.title = parts[1], parts[2], parts[3], parts[4], parts[5]
	case legacyTagRE.MatchString(line):
		parts := legacyTagRE.FindStringSubmatch(line)
		entry.version, number = parts[1], parts[2]
	case legacyPRRE.MatchString(line):
		parts := legacyPRRE.FindStringSubmatch(line)
		number, entry.title = parts[1], parts[2]
	case localRE.MatchString(line):
		return entry, true, nil
	default:
		return entry, false, nil
	}
	pr, err := parsePR(number)
	if err != nil {
		return entry, true, err
	}
	entry.pr = pr
	if entry.version != "" {
		suffix, err := versionPR(entry.version)
		if err != nil {
			return entry, true, err
		}
		if suffix != pr {
			return entry, true, fmt.Errorf("version suffix differs from PR #%d", pr)
		}
	}
	return entry, true, nil
}
