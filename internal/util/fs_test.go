package util

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// TestCopyDir_basic copies a flat source dir and checks all files arrive.
func TestCopyDir_basic(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	files := map[string]string{
		"hello.txt": "hello world",
		"data.go":   "package main",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil {
			t.Errorf("missing file %s after copy: %v", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("file %s: got %q, want %q", name, got, want)
		}
	}
}

// TestCopyDir_nested verifies subdirectory trees are replicated.
func TestCopyDir_nested(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	subdir := filepath.Join(src, "sub", "deep")
	if err := os.MkdirAll(subdir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subdir, "file.txt"), []byte("deep"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "sub", "deep", "file.txt"))
	if err != nil {
		t.Fatalf("nested file not found: %v", err)
	}
	if string(got) != "deep" {
		t.Errorf("content mismatch: got %q, want \"deep\"", got)
	}
}

// TestCopyDir_skipsEko ensures the .eko directory is never copied.
func TestCopyDir_skipsEko(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// Create a .eko directory inside src — it should NOT appear in dst.
	if err := os.MkdirAll(filepath.Join(src, ".eko"), 0755); err != nil {
		t.Fatal(err)
	}
	// Also add a normal file that SHOULD be copied.
	if err := os.WriteFile(filepath.Join(src, "real.txt"), []byte("real"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dst, ".eko")); !os.IsNotExist(err) {
		t.Error(".eko directory should not be copied to dst")
	}
	if _, err := os.Stat(filepath.Join(dst, "real.txt")); err != nil {
		t.Errorf("real.txt should have been copied: %v", err)
	}
}

// TestCopyDir_emptySource copies an empty directory without errors.
func TestCopyDir_emptySource(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("unexpected error on empty source: %v", err)
	}
}

// TestCopyDir_preservesContent checks file bytes are identical after copy.
func TestCopyDir_preservesContent(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	payload := []byte("binary\x00data\xff\xfe")
	if err := os.WriteFile(filepath.Join(src, "bin"), payload, 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(filepath.Join(dst, "bin"))
	if string(got) != string(payload) {
		t.Errorf("binary content mismatch after copy")
	}
}

func TestCopyDir_preservesFileMode(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	srcFile := filepath.Join(src, "script.sh")
	if err := os.WriteFile(srcFile, []byte("#!/bin/sh\necho hi\n"), 0751); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(srcFile, 0751); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	info, err := os.Stat(filepath.Join(dst, "script.sh"))
	if err != nil {
		t.Fatalf("copied file not found: %v", err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0751); got != want {
		t.Fatalf("copied mode mismatch: got %o, want %o", got, want)
	}
}

func TestCopyDir_preservesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink semantics differ on Windows")
	}

	src := t.TempDir()
	dst := t.TempDir()

	if err := os.WriteFile(filepath.Join(src, "target.txt"), []byte("target"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(src, "link.txt")); err != nil {
		t.Skipf("unable to create symlink in test env: %v", err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	linkPath := filepath.Join(dst, "link.txt")
	info, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("copied link not found: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("copied entry is not a symlink: mode=%v", info.Mode())
	}
	linkTarget, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatalf("failed to read copied symlink: %v", err)
	}
	if linkTarget != "target.txt" {
		t.Fatalf("copied symlink target mismatch: got %q, want %q", linkTarget, "target.txt")
	}
}

func TestShouldIgnore_Env(t *testing.T) {
	testCases := []struct {
		name     string
		isDir    bool
		expected bool
	}{
		{".env", false, true},
		{".env.local", false, true},
		{".env.development", false, true},
		{".env.production.local", false, true},
		{"env", false, false},
		{"dotenv", false, false},
		{".env", true, false},
		{".env.local", true, false},
	}

	for _, tc := range testCases {
		got := ShouldIgnore(tc.name, tc.isDir)
		if got != tc.expected {
			t.Errorf("ShouldIgnore(%q, %v) = %v; want %v", tc.name, tc.isDir, got, tc.expected)
		}
	}
}

func TestCopyDir_skipsEnv(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	if err := os.WriteFile(filepath.Join(src, ".env"), []byte("DB_PASS=secret"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, ".env.local"), []byte("API_KEY=123"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "normal.txt"), []byte("normal text"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dst, ".env")); !os.IsNotExist(err) {
		t.Error(".env file should not be copied to dst")
	}
	if _, err := os.Stat(filepath.Join(dst, ".env.local")); !os.IsNotExist(err) {
		t.Error(".env.local file should not be copied to dst")
	}
	if _, err := os.Stat(filepath.Join(dst, "normal.txt")); err != nil {
		t.Errorf("normal.txt should have been copied: %v", err)
	}
}

// resetEkoIgnoreCache clears the lazily loaded .ekoignore patterns so tests
// that change the working directory start from a clean state.
func resetEkoIgnoreCache() {
	ekoIgnoreOnce = sync.Once{}
	ekoIgnorePatterns = nil
}

func TestShouldIgnore_EkoIgnore(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	resetEkoIgnoreCache()
	t.Cleanup(resetEkoIgnoreCache)

	content := "# generated files\n*.log\n\n# directories\ntmp/\ncoverage/\nvendor\n["
	if err := os.WriteFile(".ekoignore", []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name     string
		isDir    bool
		expected bool
	}{
		{"app.log", false, true},
		{"app.log.1", false, false},
		{"app.txt", false, false},
		{"tmp", true, true},
		{"tmp", false, false},
		{"coverage", true, true},
		{"vendor", true, true},
		{"vendor", false, true},
		{"main.go", false, false},
		{".eko", true, true},
		{"node_modules", true, true},
		{".git", true, true},
	}

	for _, tc := range testCases {
		got := ShouldIgnore(tc.name, tc.isDir)
		if got != tc.expected {
			t.Errorf("ShouldIgnore(%q, %v) = %v; want %v", tc.name, tc.isDir, got, tc.expected)
		}
	}
}

func TestShouldIgnore_EkoIgnoreMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	resetEkoIgnoreCache()
	t.Cleanup(resetEkoIgnoreCache)

	if ShouldIgnore("app.log", false) {
		t.Error("app.log should not be ignored without a .ekoignore file")
	}
	if ShouldIgnore("tmp", true) {
		t.Error("tmp/ should not be ignored without a .ekoignore file")
	}
	if !ShouldIgnore(".git", true) {
		t.Error(".git should still be ignored without a .ekoignore file")
	}
}

func TestCopyDir_respectsEkoIgnore(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	t.Chdir(src)
	resetEkoIgnoreCache()
	t.Cleanup(resetEkoIgnoreCache)

	if err := os.WriteFile(".ekoignore", []byte("*.log\ntmp/\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "keep.txt"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "skip.log"), []byte("skip"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "tmp"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "tmp", "cached.bin"), []byte("cached"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyDir(src, dst, nil); err != nil {
		t.Fatalf("CopyDir returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dst, "keep.txt")); err != nil {
		t.Errorf("keep.txt should have been copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "skip.log")); !os.IsNotExist(err) {
		t.Error("skip.log should not be copied to dst")
	}
	if _, err := os.Stat(filepath.Join(dst, "tmp")); !os.IsNotExist(err) {
		t.Error("tmp directory should not be copied to dst")
	}
}
