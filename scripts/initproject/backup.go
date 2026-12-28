package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type savedFile struct {
	content []byte
	mode    os.FileMode
}

// backup holds every file that initialization or a generator can change.
type backup map[string]savedFile

func generatedDirs() []string {
	return []string{"api", filepath.Join("internal", "mock")}
}

func takeBackup() (backup, error) {
	saved := backup{}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isTextFile(path) && !isGenerated(filepath.Dir(path)) && path != markerFile {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		saved[path] = savedFile{content: content, mode: info.Mode().Perm()}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("back up the template: %w", err)
	}
	return saved, nil
}

// restore puts the original tree back. It continues after an error, so one bad
// file does not leave the others renamed.
func (b backup) restore() error {
	var failures []error
	for _, dir := range generatedDirs() {
		failures = append(failures, os.RemoveAll(dir))
	}
	for path, file := range b {
		current, err := os.ReadFile(path)
		if err == nil && bytes.Equal(current, file.content) {
			continue
		}
		failures = append(failures, os.MkdirAll(filepath.Dir(path), 0o755))
		failures = append(failures, os.WriteFile(path, file.content, file.mode))
	}
	return errors.Join(failures...)
}
