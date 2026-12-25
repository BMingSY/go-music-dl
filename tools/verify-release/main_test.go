package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	archiveName   = "music-dl-0.1.0-windows-amd64.tar.gz"
	manifestName  = "update-windows-amd64.json"
	installerName = "music-dl-setup-0.1.0-amd64.exe"
)

func releaseFixture(t *testing.T) (config, string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := config{Slug: "music-dl", Version: "0.1.0"}
	c.Updates.PublicKey = base64.StdEncoding.EncodeToString(pub)
	c.Updates.GitHub, c.Updates.TagPrefix = "BMingSY/go-music-dl", "native-v"
	root := t.TempDir()
	data := []byte("signed fixture windows-amd64")
	sum := sha256.Sum256(data)
	m := manifest{
		Version:   c.Version,
		URL:       "https://github.com/BMingSY/go-music-dl/releases/download/native-v0.1.0/" + archiveName,
		Size:      int64(len(data)),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, sum[:])),
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, archiveName, data)
	writeFixture(t, root, manifestName, encoded)
	writeFixture(t, root, installerName, []byte("installer fixture"))
	return c, root
}

func writeFixture(t *testing.T, root, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRelease(t *testing.T) {
	c, root := releaseFixture(t)
	checkWindowsRelease(t, c, root)
}

func TestIgnoreMacOSAssets(t *testing.T) {
	c, root := releaseFixture(t)
	for _, arch := range []string{"arm64", "amd64"} {
		writeFixture(t, root, "music-dl-0.1.0-"+arch+".dmg", []byte("stale installer"))
		writeFixture(t, root, "music-dl-0.1.0-darwin-"+arch+".tar.gz", []byte("stale archive"))
		writeFixture(t, root, "update-darwin-"+arch+".json", []byte("stale manifest"))
	}
	checkWindowsRelease(t, c, root)
}

func checkWindowsRelease(t *testing.T, c config, root string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "release-assets")
	if err := verify(c, root, out); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("got %d assets, want 3 Windows assets and checksums", len(files))
	}
	var want strings.Builder
	for _, name := range []string{archiveName, installerName, manifestName} {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&want, "%x  %s\n", sha256.Sum256(data), name)
	}
	sums, err := os.ReadFile(filepath.Join(out, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if string(sums) != want.String() {
		t.Fatalf("got checksums %q, want %q", sums, want.String())
	}
}

func TestRejectMissingWindowsAsset(t *testing.T) {
	for _, name := range []string{archiveName, installerName, manifestName} {
		t.Run(name, func(t *testing.T) {
			c, root := releaseFixture(t)
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
			checkRejectedRelease(t, c, root)
		})
	}
}

func TestRejectInvalidRelease(t *testing.T) {
	for _, fault := range []string{"archive", "version", "url", "signature", "size"} {
		t.Run(fault, func(t *testing.T) {
			c, root := releaseFixture(t)
			if fault == "archive" {
				writeFixture(t, root, archiveName, []byte("tampered archive"))
			} else {
				data, err := os.ReadFile(filepath.Join(root, manifestName))
				if err != nil {
					t.Fatal(err)
				}
				var m manifest
				if err := json.Unmarshal(data, &m); err != nil {
					t.Fatal(err)
				}
				switch fault {
				case "version":
					m.Version = "1.0.0"
				case "url":
					m.URL = strings.Replace(m.URL, "native-v0.1.0", "v0.1.0", 1)
				case "signature":
					m.Signature = ""
				case "size":
					m.Size++
				}
				data, err = json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				writeFixture(t, root, manifestName, data)
			}
			checkRejectedRelease(t, c, root)
		})
	}
}

func checkRejectedRelease(t *testing.T, c config, root string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "release-assets")
	if err := verify(c, root, out); err == nil {
		t.Fatal("invalid release accepted")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("invalid release staged for publishing")
	}
}
