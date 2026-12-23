package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseUpstream(t *testing.T) {
	tests := []struct {
		in      string
		module  string
		ref     string
		wantErr bool
	}{
		{"github.com/spf13/cobra", "github.com/spf13/cobra", "", false},
		{"github.com/spf13/cobra@v1.8.0", "github.com/spf13/cobra", "v1.8.0", false},
		{"github.com/spf13/cobra@my-branch", "github.com/spf13/cobra", "my-branch", false},
		{"  github.com/spf13/cobra  ", "github.com/spf13/cobra", "", false},
		{"", "", "", true},
		{"   ", "", "", true},
	}
	for _, tt := range tests {
		module, ref, err := parseUpstream(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseUpstream(%q) = (%q, %q, nil), want error", tt.in, module, ref)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseUpstream(%q) error: %v", tt.in, err)
			continue
		}
		if module != tt.module || ref != tt.ref {
			t.Errorf("parseUpstream(%q) = (%q, %q), want (%q, %q)", tt.in, module, ref, tt.module, tt.ref)
		}
	}
}

func TestResolveModule(t *testing.T) {
	m, r, err := resolveModule("github.com/a/b@v1", "github.com/c/d")
	if err != nil || m != "github.com/a/b" || r != "v1" {
		t.Errorf("flag should win: got (%q, %q, %v)", m, r, err)
	}
	m, r, err = resolveModule("", "github.com/c/d")
	if err != nil || m != "github.com/c/d" || r != "" {
		t.Errorf("config fallback: got (%q, %q, %v)", m, r, err)
	}
	_, _, err = resolveModule("", "")
	if err == nil {
		t.Error("want error when neither flag nor config")
	}
}

func TestTestNoDependentNoConfig(t *testing.T) {
	_, err := runCmd(t, "test", "--upstream", "github.com/a/b", "--upstream-path", ".", "-c", "testdata/nonexistent.toml")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error = %v, want config-not-found", err)
	}
}

func TestTestRequiresUpstreamSource(t *testing.T) {
	_, err := runCmd(t, "test", "-c", "testdata/downstream.toml")
	if err == nil || !strings.Contains(err.Error(), "provide --upstream-path or a ref") {
		t.Fatalf("error = %v, want upstream-path-required", err)
	}
}

func TestLocalDependentTrackedMakefile(t *testing.T) {
	dep := t.TempDir()
	mustWriteFile(t, filepath.Join(dep, ".gitignore"), "Makefile\n")
	mustWriteFile(t, filepath.Join(dep, "Makefile"), "test:\n\t@echo ran >> runs\n")
	for _, args := range [][]string{{"init"}, {"add", "-f", "Makefile"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dep
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	checkLocalMakefile(t, dep)
}

func TestLocalDependentSymlinkedMakefile(t *testing.T) {
	root := t.TempDir()
	dep := filepath.Join(root, "dep")
	if err := os.Mkdir(dep, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(root, "shared", "Makefile"), "test:\n\t@echo ran >> runs\n")
	if err := os.Symlink("../shared/Makefile", filepath.Join(dep, "Makefile")); err != nil {
		t.Fatal(err)
	}
	checkLocalMakefile(t, dep)
}

func checkLocalMakefile(t *testing.T, dep string) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make not on PATH")
	}
	work := t.TempDir()
	upstream := filepath.Join(work, "upstream")
	mustWriteFile(t, filepath.Join(upstream, "go.mod"), "module example.test/upstream\n\ngo 1.22\n")
	mustWriteFile(t, filepath.Join(dep, "go.mod"), "module example.test/dep\n\ngo 1.22\n")
	out, err := runCmd(t, "test", "--upstream", "example.test/upstream",
		"--upstream-path", upstream, "--dependent", dep, "--workdir", work)
	if err != nil {
		t.Fatalf("test: %v\n%s", err, out)
	}
	runs, err := os.ReadFile(filepath.Join(work, "dependent", "runs"))
	if err != nil || string(runs) != "ran\nran\n" {
		t.Fatalf("expected both make runs in the copy, got %q (%v)\n%s", runs, err, out)
	}
	if _, err := os.Stat(filepath.Join(dep, "runs")); !os.IsNotExist(err) {
		t.Fatalf("unexpected test output in original checkout: %v", err)
	}
}
