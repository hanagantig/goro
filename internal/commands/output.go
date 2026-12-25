package commands

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

// actionWidth fits the longest action name, skip-old-marker, so the paths line up.
const actionWidth = len(ActionSkipOldMarker)

func printAction(w io.Writer, f plannedFile) {
	fmt.Fprintf(w, "%-*s %s\n", actionWidth, f.action, f.path)
}

// printOldMarkerHint says why goro skipped the files with the older header and what the user can do
// with them.
func printOldMarkerHint(w io.Writer) {
	fmt.Fprintf(w, "skip-old-marker: these files carry the header of older goro versions and may hold your edits, "+
		"so goro leaves them alone. To hand a file to goro, first move your edits out of it, then replace its header line with %q; "+
		"the next update regenerates the file. To keep it as yours, delete the header line.\n", marker)
}

// printDryRun prints the plan and nothing else: one line per file whose action isn't unchanged,
// each overwrite followed by a unified diff from the file in the work dir to the regenerated one,
// and after them the hint for files with the older header when there are any.
func printDryRun(w io.Writer, files []plannedFile) error {
	hasOldMarker := false
	for _, f := range files {
		if f.action == ActionUnchanged {
			continue
		}
		printAction(w, f)
		if f.action == ActionSkipOldMarker {
			hasOldMarker = true
		}

		if f.action != ActionOverwrite {
			continue
		}
		diff, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
			A:        splitLines(f.current),
			B:        splitLines(f.rendered),
			FromFile: diffName("a", f.path),
			ToFile:   diffName("b", f.path),
			Context:  3,
		})
		if err != nil {
			return fmt.Errorf("diff %s: %w", f.path, err)
		}
		fmt.Fprint(w, diff)
	}

	if hasOldMarker {
		fmt.Fprintln(w)
		printOldMarkerHint(w)
	}

	return nil
}

// diffName names path, slash-separated, in a diff header: under prefix, as git does, unless path
// is absolute or goes up from the current directory.
func diffName(prefix, path string) string {
	if filepath.IsAbs(filepath.FromSlash(path)) || path == ".." || strings.HasPrefix(path, "../") {
		return path
	}

	return prefix + "/" + path
}

// absPath returns path made absolute, or path itself when that fails.
func absPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}

	return abs
}

// noNewline follows a last line without a newline in a unified diff, as git writes it.
const noNewline = "\n\\ No newline at end of file\n"

// splitLines splits content into the lines of a unified diff, each ending in "\n". difflib's
// SplitLines would add an empty last line to content that ends in a newline, which gives wrong
// hunk ranges and a fake line at the end of a file. A last line without a newline gets the
// noNewline marker, so it differs from the same line with a newline and the patch stays exact.
func splitLines(content []byte) []string {
	lines := strings.SplitAfter(string(content), "\n")
	last := len(lines) - 1
	if lines[last] == "" {
		return lines[:last]
	}
	lines[last] += noNewline

	return lines
}

// printSummary prints the outcome of a run that wrote its plan. init lists only what it didn't
// create; update lists what it created or overwrote. Both list the files they skipped for lack
// of the marker or for the older header and the orphans, then a line of counts and a hint for each
// kind of warning.
func printSummary(w io.Writer, command, workDir string, files []plannedFile) {
	listed := map[Action]bool{ActionSkipUnmarked: true, ActionSkipOldMarker: true, ActionOrphan: true}
	if command == "init" {
		listed[ActionSkip] = true
	} else {
		listed[ActionCreate] = true
		listed[ActionOverwrite] = true
	}

	counts := make(map[Action]int)
	printed := false
	for _, f := range files {
		counts[f.action]++
		if listed[f.action] {
			printAction(w, f)
			printed = true
		}
	}
	if printed {
		fmt.Fprintln(w)
	}

	parts := make([]string, 0, 7)
	for _, c := range []struct {
		action Action
		label  string
	}{
		{ActionCreate, "created"},
		{ActionOverwrite, "overwritten"},
		{ActionUnchanged, "unchanged"},
		{ActionSkip, "skipped as yours"},
		{ActionSkipUnmarked, "skipped without the marker"},
		{ActionSkipOldMarker, "skipped with the older header"},
		{ActionOrphan, "orphaned"},
	} {
		if n := counts[c.action]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, c.label))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "nothing to do")
	}
	fmt.Fprintf(w, "goro %s in %s: %s.\n", command, absPath(workDir), strings.Join(parts, ", "))

	if counts[ActionSkipUnmarked] > 0 {
		fmt.Fprintf(w, "skip-unmarked: these files are at paths goro generates but lack the line %q, so they are yours and goro left them alone. "+
			"Put the line back to let goro regenerate a file.\n", marker)
	}
	if counts[ActionSkipOldMarker] > 0 {
		printOldMarkerHint(w)
	}
	if counts[ActionOrphan] > 0 {
		fmt.Fprintln(w, "orphan: goro.yaml doesn't describe these files and packages; goro leaves them alone. Delete any that are left over from removed entries.")
	}
}
