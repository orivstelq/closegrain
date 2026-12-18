package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/orivstelq/closegrain"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Match against the same bounded bytes that will be analyzed.
func packageSources(dir, tags string) ([]closegrain.Source, error) {
	cfg := build.Default
	if tags != "" {
		cfg.BuildTags = strings.Split(tags, ",")
		for _, tag := range cfg.BuildTags {
			if tag == "" || strings.ContainsAny(tag, " \t\r\n") {
				return nil, errors.New("expected comma-separated build tags")
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []closegrain.Source
	remaining := closegrain.MaxSourceBytes
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name[0] == '.' || name[0] == '_' || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("%q must be a regular Go file", name)
		}
		src, err := sources([]string{filepath.Join(dir, name)})
		if err != nil {
			return nil, err
		}
		file := src[0]
		cfg.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(file.Text)), nil }
		match, err := cfg.MatchFile(dir, name)
		if err != nil {
			return nil, err
		}
		if !match {
			continue
		}
		if !cfg.CgoEnabled {
			f, err := parser.ParseFile(token.NewFileSet(), file.Name, file.Text, parser.ImportsOnly)
			if err != nil {
				return nil, err
			}
			cgo := false
			for _, imp := range f.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				if path == "C" {
					cgo = true
				}
			}
			if cgo {
				continue
			}
		}
		remaining -= len(file.Text)
		if remaining < 0 || len(files) >= closegrain.MaxFiles {
			return nil, errors.New("selected package exceeds source limits")
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, errors.New("no Go files match this build configuration")
	}
	return files, nil
}
