//go:build !unix && !windows

package fancyindex

import (
	"io/fs"
	"os"
)

func (f *FileServer) hasMultipleLinks(_ *os.File, _ fs.FileInfo) bool {
	return true
}
