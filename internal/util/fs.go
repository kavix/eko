package util

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// copyTask holds a single file-copy job dispatched to the worker pool.
type copyTask struct {
	src string
	dst string
	mode os.FileMode
}

// ekoIgnoreFile is the optional project-level exclusion file.
const ekoIgnoreFile = ".ekoignore"

// ekoIgnorePattern is one parsed line of .ekoignore.
type ekoIgnorePattern struct {
	glob    string
	dirOnly bool
}

var (
	ekoIgnoreOnce     sync.Once
	ekoIgnorePatterns []ekoIgnorePattern
)

// loadEkoIgnore parses .ekoignore from the working directory. Blank lines and
// lines starting with "#" are skipped, and a trailing "/" restricts a pattern
// to directories. A missing or unreadable file yields no patterns.
func loadEkoIgnore() {
	data, err := os.ReadFile(ekoIgnoreFile)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		dirOnly := strings.HasSuffix(line, "/")
		line = strings.TrimSuffix(line, "/")
		if line == "" {
			continue
		}
		ekoIgnorePatterns = append(ekoIgnorePatterns, ekoIgnorePattern{glob: line, dirOnly: dirOnly})
	}
}

// matchesEkoIgnore reports whether name matches a pattern from .ekoignore.
// Patterns are matched against the base name with filepath.Match; malformed
// patterns are skipped.
func matchesEkoIgnore(name string, isDir bool) bool {
	ekoIgnoreOnce.Do(loadEkoIgnore)
	for _, p := range ekoIgnorePatterns {
		if p.dirOnly && !isDir {
			continue
		}
		if ok, err := filepath.Match(p.glob, name); err == nil && ok {
			return true
		}
	}
	return false
}

// ShouldIgnore reports whether a file or directory should be ignored by Eko.
// Built-in paths are always ignored; an optional .ekoignore in the working
// directory can add glob patterns on top of them.
func ShouldIgnore(name string, isDir bool) bool {
	if isDir {
		switch name {
		case ".eko", ".git", "node_modules", ".next", "build", "out", "dist":
			return true
		}
	} else {
		if exePath, err := os.Executable(); err == nil {
			if name == filepath.Base(exePath) {
				return true
			}
		}
		if name == "eko" || name == "eko.exe" || name == ".eko_env_restore.sh" || name == ".eko_env_vars.json" || name == ".env" || strings.HasPrefix(name, ".env.") {
			return true
		}
	}
	return matchesEkoIgnore(name, isDir)
}

// CopyDir copies all files from src to dst concurrently, skipping ignored items.
//
// Strategy:
//  1. Walk the source tree serially to preserve the guarantee that parent
//     directories always exist before any worker tries to write into them.
//  2. Dispatch every file path to a fixed-size worker pool (NumCPU workers)
//     so multiple files are copied in parallel, saturating both CPU and I/O.
//  3. Collect the first error from any worker and return it after draining.
//
// The optional onProgress callback is invoked after each file is copied.
func CopyDir(src, dst string, onProgress func()) error {
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return err
	}

	numWorkers := runtime.NumCPU()
	tasks := make(chan copyTask, numWorkers*2)
	errs := make(chan error, numWorkers)

	// Start worker pool.
	var wg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range tasks {
				if err := copyFile(t.src, t.dst, t.mode); err != nil {
					errs <- err
					return
				}
				if onProgress != nil {
					onProgress()
				}
			}
		}()
	}

	// Walk serially: create dirs immediately, enqueue file copies.
	walkErr := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if ShouldIgnore(filepath.Base(path), info.IsDir()) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip the destination directory itself.
		absPath, _ := filepath.Abs(path)
		if info.IsDir() && absPath == absDst {
			return filepath.SkipDir
		}

		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)

		if info.IsDir() {
			// Create directories synchronously so workers never race on mkdir.
			return os.MkdirAll(target, 0755)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(linkTarget, target)
		}

		// Non-blocking check: bail early if a worker already reported an error.
		select {
		case err := <-errs:
			errs <- err // put it back so the final drain sees it
			return err
		default:
		}

		tasks <- copyTask{src: path, dst: target, mode: info.Mode()}
		return nil
	})

	close(tasks)
	wg.Wait()
	close(errs)

	// Walk error takes priority; otherwise return the first worker error.
	if walkErr != nil {
		return walkErr
	}
	return <-errs // nil if the channel is empty
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode.Perm())
}
