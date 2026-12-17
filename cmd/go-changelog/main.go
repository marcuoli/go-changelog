package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	changelog "github.com/marcuoli/go-changelog"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Usage: go-changelog release|snapshot [flags]")
		return 2
	}
	mode := args[0]
	if mode == "help" || mode == "--help" || mode == "-h" {
		fmt.Fprintln(stdout, "Usage: go-changelog release|snapshot [flags]\nRun go-changelog <command> -h for details.")
		return 0
	}
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(stderr)
	sourcePath := flags.String("source", "", "maintained Markdown changelog path")
	var metadata, version, label *string
	switch mode {
	case "release":
		metadata = flags.String("metadata", "", "JSON file with verified tags, merges and publication metadata")
	case "snapshot":
		version = flags.String("version", "", "full snapshot version")
		label = flags.String("source-label", "CHANGELOG.md", "source label in snapshot description")
	default:
		fmt.Fprintf(stderr, "go-changelog: unknown command %q\n", mode)
		return 2
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *sourcePath == "" ||
		(mode == "release" && *metadata == "") || (mode == "snapshot" && *version == "") {
		flags.Usage()
		return 2
	}
	source, err := os.ReadFile(*sourcePath)
	if err != nil {
		return report(stderr, err)
	}
	var out changelog.Output
	if mode == "snapshot" {
		out, err = changelog.RenderSnapshot(source, *version, *label)
	} else {
		input, readErr := readMetadata(*metadata)
		if readErr != nil {
			return report(stderr, readErr)
		}
		out, err = changelog.RenderRelease(source, input)
	}
	if err != nil {
		return report(stderr, err)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return report(stderr, err)
	}
	return 0
}

func readMetadata(path string) (changelog.ReleaseInput, error) {
	var input changelog.ReleaseInput
	f, err := os.Open(path)
	if err != nil {
		return input, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return input, fmt.Errorf("read release metadata: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return input, fmt.Errorf("metadata must contain exactly one JSON document")
	}
	return input, nil
}

func report(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "go-changelog: %v\n", err)
	return 1
}
