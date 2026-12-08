//go:build unix

package fancyindex

import (
	"io/fs"
	"os"
	"syscall"
)

func (f *FileServer) hasMultipleLinks(_ *os.File, info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return !ok || stat.Nlink > 1
}
