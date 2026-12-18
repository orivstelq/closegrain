package main

import (
	"bytes"
	"context"
	"encoding/json"
	"go/build"
	"os"
	"path/filepath"
	"testing"

	"github.com/orivstelq/closegrain"
)

func TestCLIReportsFindingsAndIncompleteAnalysis(t *testing.T) {
	cases := []struct {
		file   string
		flags  []string
		exit   int
		report bool
	}{
		{"leak.go", nil, 1, true},
		{"safe.go", nil, 0, true},
		{"branch.go", []string{"-fail-on", "definite"}, 0, true},
		{"unsupported.go", []string{"-fail-on", "none"}, 3, true},
		{"missing.go", nil, 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			file := filepath.Join("..", "..", "testdata", "corpus", tc.file)
			args := append(append([]string{"-format", "json", "-cfg"}, tc.flags...), file)
			if code := run(context.Background(), args, &stdout, &stderr); code != tc.exit {
				t.Fatalf("exit %d, want %d: %s\n%s", code, tc.exit, stdout.String(), stderr.String())
			}
			if tc.report {
				var report closegrain.Report
				if err := json.Unmarshal(stdout.Bytes(), &report); err != nil || len(report.Graphs) == 0 {
					t.Fatalf("missing structured report: %s (%v)", stdout.String(), err)
				}
			}
		})
	}
}

func TestPackageSelection(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if got := run(context.Background(), args, &stdout, &stderr); got != want {
			t.Fatalf("%v got %d want %d: %s %s", args, got, want, stdout.String(), stderr.String())
		}
	}
	check(2, "-package", dir)
	write("bad_test.go", "bad")
	write("_hidden.go", "bad")
	other := "windows"
	if build.Default.GOOS == "windows" {
		other = "linux"
	}
	write("other_"+other+".go", "bad")
	for _, name := range []string{"leak", "safe"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "corpus", name+".go"))
		if err != nil {
			t.Fatal(err)
		}
		tag := "audit"
		if name == "safe" {
			tag = "!audit"
		}
		write(name+".go", "//go:build "+tag+"\n\n"+string(src))
	}
	check(0, "-package", dir)
	check(1, "-package", dir, "-tags", "audit")
	check(2, "-package", dir, "safe.go")
	check(2, "-tags", "audit", filepath.Join(dir, "safe.go"))
	check(2, "-package", dir, "-tags", "audit,")
	write("invalid.go", "//go:build foo &&\n\npackage examples")
	check(2, "-package", dir)
}
