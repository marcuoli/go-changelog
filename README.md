# go-changelog

A Go library and command-line tool for maintained Markdown changelogs. The same source produces full distribution history, release notes for
the interval since the previous published release, and offline snapshot notes.

## Source format

Maintain the history newest first. Use one heading per tagged PR, then its
summary bullets. Links and issue references are authored in the source.
Use the actual PR number in both the version suffix and the heading.

```markdown
# Changelog

## 1.2.0+20261216.42 (pending merge time - PR #42 [pending commit]: feat: add reports)

- **#41:** Add the report command.

## Entry format for future merges

Add one section per merged PR.
```

Existing dated PR and local sections are retained. Older untagged or local
sections contribute their summaries to the surrounding release notes and
snapshots. Tracking prose, the introduction, summaries and authoring template stay in full
history. Release notes preserve intervening tagged versions even if they had no
distribution assets. For the first published release they include the
documented baseline. Input UTF-8 BOM and CRLF are normalized to UTF-8 and LF.

## Use from Go or a release script

Import `github.com/marcuoli/go-changelog` and call
`RenderRelease(source, metadata)` or `RenderSnapshot(source, version, sourceLabel)`.
The library returns `Output{History, Notes}`.

From the module checkout, with Go 1.27.5 or later:

```powershell
go run ./cmd/go-changelog release -source CHANGELOG.md -metadata release.json
go run ./cmd/go-changelog snapshot -source CHANGELOG.md -version 1.2.0-snapshot+20261216.42
```

The CLI emits one JSON document with `history` and `notes` strings. Decode the
strings and write the resulting UTF-8 bytes to the independent package and
release-page destinations. Treat all diagnostics on stderr and nonzero exit
codes as failures. The library does not need a forge login or Git checkout.

Example `release.json` for the first published release:

```json
{
  "version": "1.2.0+20261216.42",
  "head": "1234567890abcdef1234567890abcdef12345678",
  "time_zone": "America/Sao_Paulo",
  "tags": [
    {"name": "v1.2.0+20261216.42", "commit": "1234567890abcdef1234567890abcdef12345678"}
  ],
  "merges": [
    {"pr": 42, "commit": "1234567890abcdef1234567890abcdef12345678", "merged_at": "2026-12-16T19:05:00-03:00"}
  ],
  "published_tags": []
}
```

The caller resolves the build HEAD and peels tags to their full Git commit
IDs. Supply **every reachable canonical tag** on that history from the
maintained baseline, including tags with no distribution. Supply merge metadata
for those PRs, using the forge's actual merge event timestamp with an explicit
offset. Set `published_tags` to all verified, reachable, non-draft canonical
release tags in that inventory. The renderer checks tag, merge and document
agreement. Reachability, completeness of forge discovery, credentials,
artifact checksums and publication are owned by the calling release workflow.

Use the calling app's guarded atomic replacement after the exact history bytes
have been published and verified. The CLI reads the maintained source and emits
the candidate bytes for review without editing the source file.

## Install the CLI

With Go 1.27.5 or later, install a specific module version:

```sh
go install github.com/marcuoli/go-changelog/cmd/go-changelog@v0.1.1
```

Omit the version in source imports. Use the plain version tag in Go commands.
Release pages use a longer tag of the form
`vMAJOR.MINOR.PATCH+YYYYMMDD.PR`. Both tags identify the same release commit.

The examples and test fixtures use synthetic release data.
