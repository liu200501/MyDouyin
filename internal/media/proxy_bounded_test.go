package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// An AList encrypted (/p/) relay never answers open-ended or whole-tail
// ranges, but serves bounded chunks immediately. BoundedPreflight must keep
// every upstream read finite, not only the initial probe.
func TestStreamProxyBoundedPreflightChunksAllUpstreamRanges(t *testing.T) {
	t.Parallel()
	payload := bytes.Repeat([]byte("0123456789abcdef"), (vodUpstreamRangeLimit+vodHeadCacheSize+4096)/16)
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, span)
		mu.Unlock()
		parts := strings.SplitN(strings.TrimPrefix(span, "bytes="), "-", 2)
		if len(parts) != 2 || parts[1] == "" {
			t.Errorf("upstream got an open-ended range %q", span)
			http.Error(w, "open-ended range unsupported", http.StatusRequestTimeout)
			return
		}
		start, err1 := strconv.ParseInt(parts[0], 10, 64)
		end, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil || end < start || end-start+1 > vodUpstreamRangeLimit {
			t.Errorf("upstream got an oversized range %q", span)
			http.Error(w, "range too large", http.StatusRequestTimeout)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	pu, release, err := localProxy.registerOptions(context.Background(), srv.URL+"/clip.mp4", StreamOptions{BoundedPreflight: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	// Playback asks for the rest of the file with an open-ended range, as
	// Media Foundation does; the proxy must split that into bounded chunks.
	req, _ := http.NewRequest(http.MethodGet, pu, nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-", vodHeadCacheSize))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(got, payload[vodHeadCacheSize:]) {
		t.Fatalf("bounded playback mismatch: status=%d len=%d want=%d", resp.StatusCode, len(got), len(payload)-vodHeadCacheSize)
	}
	mu.Lock()
	seen := append([]string(nil), ranges...)
	mu.Unlock()
	if len(seen) < 3 {
		t.Fatalf("upstream range requests = %v, want probe plus at least two bounded chunks", seen)
	}
	if seen[0] != fmt.Sprintf("bytes=0-%d", vodHeadCacheSize-1) {
		t.Fatalf("preflight range = %q, want bounded head", seen[0])
	}
}
