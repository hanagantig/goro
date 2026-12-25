package commands

import (
	"errors"
	"io"
)

// Options control one run of Init, Update or an Add function.
type Options struct {
	// SkipGoMod leaves out the `go mod init` and `go mod tidy` steps. They run the go tool and
	// need the network, so in-process tests set it.
	SkipGoMod bool

	// DryRun makes Init, Update and the Add functions print and return their actions without
	// writing anything: one line per file whose action isn't unchanged, a unified diff for each
	// overwrite, a closing hint when a file's action is skip-old-marker, and nothing else. The
	// goro.yaml that init would save or add would change comes first. It also leaves out the go
	// mod steps. Init still refuses an existing goro project, and Update and the Add functions a
	// work dir without one.
	DryRun bool

	// Out receives the printed report. Nil means os.Stdout.
	Out io.Writer
}

// ErrProjectExists is returned, wrapped, by Init when the work dir already holds a goro project:
// a Go file in internal/app carries the marker or the older header.
var ErrProjectExists = errors.New("the work dir already holds a goro project; run goro update instead")

// ErrNoProject is returned, wrapped, by Update and the Add functions when the work dir holds no
// goro project: none of the internal/app files goro generates is there, with or without a marker.
var ErrNoProject = errors.New("the work dir holds no goro project; run goro init to start one, " +
	"or point work_dir in goro.yaml or --config to the project")

// Action is what a run of Update does, or would do, with one path in the work dir.
type Action string

const (
	// ActionCreate: the file is missing, goro writes it.
	ActionCreate Action = "create"
	// ActionOverwrite: a generated file whose content changes, goro rewrites it.
	ActionOverwrite Action = "overwrite"
	// ActionUnchanged: a generated file that is already up to date, goro doesn't write it.
	ActionUnchanged Action = "unchanged"
	// ActionSkip: a user-owned file that exists, goro never touches it.
	ActionSkip Action = "skip"
	// ActionSkipUnmarked: a file at a generated path without the generated marker. It belongs
	// to the user; goro doesn't write it and warns about it.
	ActionSkipUnmarked Action = "skip-unmarked"
	// ActionSkipOldMarker: a file at a generated path other than internal/app/container.go whose
	// only marker is the header older goro versions wrote. Those versions never regenerated it, so
	// it may hold the user's edits; goro doesn't write it and says how to hand it over or keep it
	// (ADR 0004).
	ActionSkipOldMarker Action = "skip-old-marker"
	// ActionOrphan: code that goro.yaml doesn't list (a use case method file, a service or
	// adapter package, a dep_*.go file). goro keeps it and reports it.
	ActionOrphan Action = "orphan"
)

// FileAction is one entry of a Report.
type FileAction struct {
	// Path is relative to the work dir, with forward slashes. For an orphaned package it is
	// the package directory, such as internal/service/mailer.
	Path   string
	Action Action
}

// Report lists what Update did, or would do under DryRun: one entry per file goro generates and
// per orphan, sorted by path. Dep files that goro doesn't create next to a usecase.go or
// service.go it skips (skip-unmarked, skip-old-marker) aren't listed.
type Report struct {
	Files []FileAction
}
