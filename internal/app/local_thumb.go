package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const localThumbScheme = "localthumb:"

func localThumbURL(path string) string {
	return localThumbScheme + base64.RawURLEncoding.EncodeToString([]byte(path))
}

func localThumbCacheFile(a *app, path string) string {
	sum := sha256.Sum256([]byte(path))
	dir := programTempThumbDir()
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, hex.EncodeToString(sum[:16])+".jpg")
}

func (a *app) localThumbBytes(u string) ([]byte, bool, error) {
	if !strings.HasPrefix(u, localThumbScheme) {
		return nil, false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(u, localThumbScheme))
	if err != nil {
		return nil, true, err
	}
	path := string(raw)
	info, statErr := os.Stat(path)
	cache := localThumbCacheFile(a, path)
	if cache != "" && statErr == nil {
		if ci, err := os.Stat(cache); err == nil && !ci.ModTime().Before(info.ModTime()) {
			if data, err := os.ReadFile(cache); err == nil && len(data) > 0 {
				return data, true, nil
			}
		}
	}
	data, err := makeLocalThumbnail(path, 320)
	if err != nil {
		return nil, true, err
	}
	if cache != "" {
		_ = writeFileAtomic(filepath.Dir(cache), cache, data)
	}
	return data, true, nil
}

func makeLocalThumbnail(path string, size int) ([]byte, error) {
	if data, err := nativeLocalThumbnail(path, size); err == nil && len(data) > 0 {
		return data, nil
	}
	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		args := []string{"-nostdin", "-v", "error", "-ss", "1", "-i", path, "-frames:v", "1",
			"-vf", "scale=320:-2:force_original_aspect_ratio=decrease", "-q:v", "5", "-f", "image2pipe", "-vcodec", "mjpeg", "pipe:1"}
		cmd1 := exec.CommandContext(ctx, ffmpeg, args...)
		hideExecWindow(cmd1)
		if out, err := cmd1.Output(); err == nil && len(out) > 0 {
			return out, nil
		}
		args[4] = "0"
		cmd2 := exec.CommandContext(ctx, ffmpeg, args...)
		hideExecWindow(cmd2)
		if out, err := cmd2.Output(); err == nil && len(out) > 0 {
			return out, nil
		}
	}
	return nil, os.ErrNotExist
}
