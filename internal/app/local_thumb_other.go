//go:build !windows

package app

import "errors"

func nativeLocalThumbnail(path string, size int) ([]byte, error) {
	return nil, errors.New("no native thumbnail provider")
}
