// Copyright 2017 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"io"
	"net/http"
	"os"
	"strings"
)

// OnlyFilesFS implements an http.FileSystem without `Readdir` functionality.
type OnlyFilesFS struct {
	FileSystem http.FileSystem
}

// Open passes `Open` to the upstream implementation without `Readdir` functionality.
// Directories without an index.html file, or whose index.html is a directory, are
// reported as not found so that disabling directory listing does not reveal which
// directories exist.
func (o OnlyFilesFS) Open(name string) (http.File, error) {
	f, err := o.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}

	if info, err := f.Stat(); err == nil && info.IsDir() {
		index := strings.TrimSuffix(name, "/") + "/index.html"
		indexFile, err := o.FileSystem.Open(index)
		if err != nil {
			_ = f.Close()
			return nil, os.ErrNotExist
		}
		indexInfo, statErr := indexFile.Stat()
		_ = indexFile.Close()
		if statErr != nil || indexInfo.IsDir() {
			_ = f.Close()
			return nil, os.ErrNotExist
		}
	}

	return neutralizedReaddirFile{f}, nil
}

// neutralizedReaddirFile wraps http.File with a specific implementation of `Readdir`.
type neutralizedReaddirFile struct {
	http.File
}

// Readdir overrides the http.File default implementation and returns no entries.
// For n > 0 it reports io.EOF, as the http.File contract requires when a call
// returns an empty slice.
func (n neutralizedReaddirFile) Readdir(count int) ([]os.FileInfo, error) {
	// this disables directory listing
	if count > 0 {
		return nil, io.EOF
	}
	return nil, nil
}

// Dir returns an http.FileSystem that can be used by http.FileServer().
// It is used internally in router.Static().
// if listDirectory == true, then it works the same as http.Dir(),
// otherwise it returns a filesystem that prevents http.FileServer() to list the directory files.
func Dir(root string, listDirectory bool) http.FileSystem {
	fs := http.Dir(root)

	if listDirectory {
		return fs
	}

	return &OnlyFilesFS{FileSystem: fs}
}
