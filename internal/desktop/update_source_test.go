package desktop

import (
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReleaseSourceChecksLatestAndDownloadsTheOfferedVersion(t *testing.T) {
	const releases = "https://github.com/BMingSY/go-music-dl/releases/"
	const archive = releases + "download/native-v0.1.10/music-dl-0.1.10-windows-amd64.tar.gz"
	const manifest = `{"version":"0.1.10","url":"` + archive + `","signature":"fixture"}`
	const target = "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	steps := []struct{ url, redirect, body string }{
		{releases + "latest/download/" + target, releases + "download/native-v0.1.10/" + target, ""},
		{releases + "download/native-v0.1.10/" + target, "https://release-assets.githubusercontent.com/manifest", ""},
		{"https://release-assets.githubusercontent.com/manifest", "", manifest},
		{archive, "https://release-assets.githubusercontent.com/archive", ""},
		{"https://release-assets.githubusercontent.com/archive", "", "archive bytes"},
	}
	source := releaseSource{transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		if len(steps) == 0 || req.Method != http.MethodGet || req.URL.String() != steps[0].url {
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
		}
		step := steps[0]
		steps = steps[1:]
		resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(step.body))}
		if step.redirect != "" {
			resp.StatusCode = http.StatusFound
			resp.Header = http.Header{"Location": {step.redirect}}
		}
		return resp, nil
	})}
	body, err := source.Manifest(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	body.Close()
	if err != nil || string(data) != manifest || len(steps) != 2 {
		t.Fatalf("check must only fetch the manifest: %q, %v, remaining %d", data, err, len(steps))
	}
	body, err = source.Open(t.Context(), archive)
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(body)
	body.Close()
	if err != nil || string(data) != "archive bytes" || len(steps) != 0 {
		t.Fatalf("download: %q, %v, remaining %d", data, err, len(steps))
	}
}

func TestReleaseSourceRejectsUntrustedArchiveAndDowngrade(t *testing.T) {
	calls := 0
	source := releaseSource{transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"http://example.com/asset"}},
			Body:       http.NoBody,
		}, nil
	})}
	for _, url := range []string{
		"http://github.com/BMingSY/go-music-dl/releases/download/native-v1/archive",
		"https://github.com/other/repo/releases/download/native-v1/archive",
	} {
		if _, err := source.Open(t.Context(), url); err == nil || calls != 0 {
			t.Fatalf("unexpected archive request for %q", url)
		}
	}
	if _, err := source.Manifest(t.Context(), false); err == nil || calls != 1 {
		t.Fatalf("insecure redirect: calls=%d, err=%v", calls, err)
	}
}

func TestReleaseSourceReturnsHTTPAndContextErrors(t *testing.T) {
	requests := 0
	source := releaseSource{transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
	})}
	if _, err := source.Manifest(t.Context(), false); err == nil || !strings.Contains(err.Error(), "404") || requests != 1 {
		t.Fatalf("missing manifest: requests=%d, err=%v", requests, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := source.Manifest(ctx, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled check: %v", err)
	}
}

func TestReleaseSourceRetriesDroppedManifestConnectionOnce(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		requests := 0
		source := releaseSource{transport: updateTransport(func(req *http.Request) (*http.Response, error) {
			requests++
			if requests == 1 || persistent {
				return nil, io.EOF
			}
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		})}
		body, err := source.Manifest(t.Context(), false)
		if body != nil {
			body.Close()
		}
		if requests != 2 || (persistent && !errors.Is(err, io.EOF)) || (!persistent && err != nil) {
			t.Fatalf("persistent=%v: requests=%d, err=%v", persistent, requests, err)
		}
	}
}
