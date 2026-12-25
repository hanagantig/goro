package commands_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hanagantig/goro/internal/commands"
	"github.com/hanagantig/goro/internal/config"
)

// Rules under test: update and add work on a project, so they refuse a work dir without one. A
// project is there when the work dir holds at least one of the internal/app files goro generates,
// with or without a marker.

// appFiles are the internal/app files goro generates.
var appFiles = []string{
	"internal/app/app.go",
	"internal/app/container.go",
	"internal/app/database.go",
	"internal/app/http.go",
	"internal/app/logger.go",
}

// assertNoProject checks that err is ErrNoProject with a message that names the work dir and says
// how to go on.
func assertNoProject(t *testing.T, err error, workDir string) {
	t.Helper()

	if !errors.Is(err, commands.ErrNoProject) {
		t.Errorf("error = %v, want ErrNoProject", err)
		return
	}
	for _, want := range []string{workDir, "goro init", "work_dir", "--config"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't mention %s", err, want)
		}
	}
}

func TestUpdateRefusesDirWithoutProject(t *testing.T) {
	dirs := []struct {
		name  string
		files map[string]string
	}{
		{name: "an empty dir"},
		{name: "a dir with only goro.yaml", files: map[string]string{"goro.yaml": baseConfig}},
		{
			name: "a dir with Go code goro didn't make",
			files: map[string]string{
				"main.go":                "package main\n\nfunc main() {}\n",
				"internal/app/server.go": "package app\n",
			},
		},
		{name: "a dir where internal/app is a file", files: map[string]string{"internal/app": "not a directory\n"}},
		{name: "a dir where internal is a file", files: map[string]string{"internal": "not a directory\n"}},
	}

	for _, d := range dirs {
		for _, dryRun := range []bool{false, true} {
			name := d.name
			if dryRun {
				name += ", dry run"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				for path, content := range d.files {
					writeFile(t, dir, path, content)
				}
				ageFiles(t, dir)
				before := snapshot(t, dir)

				var out bytes.Buffer
				report, err := commands.Update(newConfig(t, dir), commands.Options{SkipGoMod: true, DryRun: dryRun, Out: &out})

				assertNoProject(t, err, dir)
				if len(report.Files) != 0 || out.Len() != 0 {
					t.Errorf("update reported %d files and printed %d bytes, want nothing", len(report.Files), out.Len())
				}
				assertNoChanges(t, before, snapshot(t, dir))
			})
		}
	}
}

// TestUpdateNamesWorkDirWhenItCantCheck: when goro can't tell whether the work dir holds a project,
// the error says which command failed and where, and nothing is written.
func TestUpdateNamesWorkDirWhenItCantCheck(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "internal", "app")
	if err := os.MkdirAll(appDir, 0o775); err != nil {
		t.Fatal(err)
	}
	// A symlink to itself: stat fails, but not because the file is missing.
	if err := os.Symlink("app.go", filepath.Join(appDir, "app.go")); err != nil {
		t.Skipf("can't make a symlink: %v", err)
	}

	_, err := commands.Update(newConfig(t, dir), commands.Options{SkipGoMod: true, Out: io.Discard})

	if err == nil {
		t.Fatal("update succeeded, want an error")
	}
	if errors.Is(err, commands.ErrNoProject) {
		t.Errorf("error = %v, want the stat error, not ErrNoProject", err)
	}
	if want := "update " + dir + ": "; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error = %q, want it to start with %q", err, want)
	}
	for _, path := range []string{"internal/app/container.go", "internal/usecase", "main.go"} {
		if exists(dir, path) {
			t.Errorf("update wrote %s", path)
		}
	}
}

func TestAddRefusesDirWithoutProject(t *testing.T) {
	adds := []struct {
		name string
		run  func(path string, opts commands.Options) (commands.Report, error)
	}{
		{"add usecase", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddUseCase(p, "SignOut", opts)
		}},
		{"add service", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddService(p, config.Service{Name: "Billing", Methods: []string{"Charge"}}, opts)
		}},
		{"add adapter", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddAdapter(p, config.Adapter{Name: "PaymentsRepo", Storage: "pgsqlx"}, opts)
		}},
		{"add method to a service", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddMethod(p, "Users.Delete", opts)
		}},
		{"add method to an adapter", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddMethod(p, "UserRepo.Save", opts)
		}},
		// The missing project comes first: a wrong work dir can also hold a config that lacks
		// what the add needs.
		{"add method to an unknown name", func(p string, opts commands.Options) (commands.Report, error) {
			return commands.AddMethod(p, "Payments.Save", opts)
		}},
	}

	for _, a := range adds {
		for _, dryRun := range []bool{false, true} {
			name := a.name
			if dryRun {
				name += ", dry run"
			}
			t.Run(name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				dir := t.TempDir()
				writeFile(t, dir, "goro.yaml", readTestdata(t, "add/goro.yaml"))
				ageFiles(t, dir)
				before := snapshot(t, dir)

				var out bytes.Buffer
				report, err := a.run(filepath.Join(dir, "goro.yaml"), commands.Options{SkipGoMod: true, DryRun: dryRun, Out: &out})

				assertNoProject(t, err, dir)
				if len(report.Files) != 0 || out.Len() != 0 {
					t.Errorf("%s reported %d files and printed %d bytes, want nothing", a.name, len(report.Files), out.Len())
				}
				assertNoChanges(t, before, snapshot(t, dir))
			})
		}
	}
}

// TestUpdateAcceptsProjectTheUserTookOver: a user who deleted the marker of every internal/app
// file still has a project.
func TestUpdateAcceptsProjectTheUserTookOver(t *testing.T) {
	dir := t.TempDir()
	initProject(t, newConfig(t, dir))
	for _, path := range appFiles {
		writeFile(t, dir, path, removeMarker(readFile(t, dir, path)))
	}

	cfg := newConfig(t, dir)
	cfg.UseCase.Methods = append(cfg.UseCase.Methods, "SignOut")
	report := update(t, cfg)

	assertCreated(t, report, dir, "internal/usecase/sign_out.go")
	for _, path := range appFiles {
		assertAction(t, report, path, commands.ActionSkipUnmarked)
	}
}

// TestUpdateAcceptsProjectWithOneAppFile: each internal/app file goro generates proves a project
// on its own, so update can bring the others back.
func TestUpdateAcceptsProjectWithOneAppFile(t *testing.T) {
	for _, path := range appFiles {
		t.Run(path, func(t *testing.T) {
			source := t.TempDir()
			initProject(t, newConfig(t, source))
			dir := t.TempDir()
			writeFile(t, dir, "goro.yaml", baseConfig)
			writeFile(t, dir, path, readFile(t, source, path))

			update(t, newConfig(t, dir))

			assertMatchesFreshInit(t, dir, newConfig(t, dir))
		})
	}
}

// TestAppFilesMatchFreshInit: both lists of the internal/app files, the one update and add tell a
// project by and the one in these tests, are kept by hand, so a new or renamed template must fail
// here.
func TestAppFilesMatchFreshInit(t *testing.T) {
	dir := t.TempDir()
	initProject(t, newConfig(t, dir))

	generated := make([]string, 0, len(appFiles))
	for path, e := range snapshot(t, dir) {
		if ok, _ := filepath.Match("internal/app/*.go", path); ok && !e.isDir {
			generated = append(generated, path)
		}
	}
	slices.Sort(generated)

	checked := make([]string, 0, len(commands.AppFiles))
	for _, name := range commands.AppFiles {
		checked = append(checked, "internal/app/"+name)
	}
	slices.Sort(checked)

	if !slices.Equal(checked, generated) {
		t.Errorf("appFiles in marker.go = %v, want the files init generates: %v", checked, generated)
	}
	if tested := slices.Sorted(slices.Values(appFiles)); !slices.Equal(tested, generated) {
		t.Errorf("appFiles in the tests = %v, want the files init generates: %v", tested, generated)
	}
}
