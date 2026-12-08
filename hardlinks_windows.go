//go:build windows

package fancyindex

import (
	"io/fs"
	"os"
	"syscall"
)

func (f *FileServer) hasMultipleLinks(file *os.File, _ fs.FileInfo) bool {
	var stat syscall.ByHandleFileInformation
	err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &stat)
	return err != nil || stat.NumberOfLinks > 1
}
