package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const (
	projectURL        = "https://github.com/BMingSY/go-music-dl"
	releasesURL       = projectURL + "/releases/"
	latestManifestURL = releasesURL + "latest/download/update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
)

// MyGo's native-v feed lists releases through the GitHub API. Our release
// workflow marks the signed desktop release as Latest, so we can fetch its
// manifest directly and let MyGo compare versions and verify the archive.
type releaseSource struct {
	transport http.RoundTripper
}

func (s releaseSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	const timeout = 25 * time.Second
	body, err := s.get(ctx, latestManifestURL, timeout)
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return body, err
	}
	// The connection to GitHub or its asset host can close before headers
	// arrive. Retry this small GET once, never an HTTP rejection.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(500 * time.Millisecond):
		return s.get(ctx, latestManifestURL, timeout)
	}
}

func (s releaseSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	// Keep the versioned URL from the manifest even if Latest moves.
	if !strings.HasPrefix(url, releasesURL+"download/") {
		return nil, errors.New("unexpected release asset URL")
	}
	return s.get(ctx, url, 30*time.Minute)
}

func (s releaseSource) get(ctx context.Context, rawURL string, timeout time.Duration) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mygo-updater")
	client := http.Client{
		Transport: s.transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) >= 10 {
				return errors.New("invalid update redirect")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		// Redirect URLs may contain temporary credentials. Keep them out of logs.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return nil, fmt.Errorf("update request: %w", requestErr.Err)
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("update request: HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
