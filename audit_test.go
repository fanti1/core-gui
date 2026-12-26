// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// APIs that read or write another process, inject code or debug it, and network
// access. docs/TECHNICAL.md promises that none of them is used.
var forbidden = regexp.MustCompile(`(?i)ReadProcessMemory|WriteProcessMemory|VirtualAllocEx|VirtualProtectEx|` +
	`CreateRemoteThread|QueueUserAPC|SetWindowsHook|DebugActiveProcess|NtOpenProcess|` +
	`VM_READ|VM_WRITE|VM_OPERATION|PROCESS_ALL_ACCESS|PROCESS_CREATE_THREAD|PROCESS_DUP_HANDLE|SYNCHRONIZE|` +
	`ptrace|process_vm_|/mem\b|/dev/kmem|winhttp|wininet|ws2_32|^"net/http"$|^"net"$`)

// allowed lists exact exceptions, "file: token".
var allowed = map[string]bool{
	`platform_linux.go: "net"`: true, // abstract unix socket used as the single-instance lock
}

// TestForbiddenAPIs checks identifiers and strings of every non-test file; comments
// may name these APIs to say they are not used.
func TestForbiddenAPIs(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		checked++
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var s string
			switch n := n.(type) {
			case *ast.Ident:
				s = n.Name
			case *ast.BasicLit:
				s = n.Value
			}
			if s != "" && forbidden.MatchString(s) && !allowed[filepath.ToSlash(path)+": "+s] {
				t.Errorf("%s: forbidden API %s", fset.Position(n.Pos()), s)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 10 {
		t.Fatalf("only %d files checked", checked)
	}
}

// Every source file carries the license header.
func TestLicenseHeaders(t *testing.T) {
	_ = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments|parser.PackageClauseOnly)
		if err != nil {
			return err
		}
		if len(f.Comments) == 0 || !strings.HasPrefix(f.Comments[0].List[0].Text, "// SPDX-License-Identifier: GPL-3.0-only") {
			t.Errorf("%s: missing SPDX header", path)
		}
		return nil
	})
}
