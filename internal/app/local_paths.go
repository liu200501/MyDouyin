package app

import (
	"os"
	"path/filepath"
)

// programRootDir is the directory that holds the running executable (or the
// working directory in tests). Local thumbnail and video-info caches live
// there so portable installs keep them beside the app.
func programRootDir() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func programTempThumbDir() string {
	return filepath.Join(programRootDir(), "temp")
}

func programVideoInfoDir() string {
	return filepath.Join(programRootDir(), "video_info")
}
