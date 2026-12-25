package desktop

import (
	"testing"

	"github.com/BMingSY/go-music-dl/internal/playback"
	"github.com/egoist/mygo/ui"
)

func TestPlayingSourceReplacesCatalogEstimate(t *testing.T) {
	s := songListFixture(30)
	s.results = s.results[:1]
	s.current = &s.results[0]
	s.playerExpanded = true
	tt := ui.NewTester(s.view, 1200, 820)
	if !tt.HasText("参考 320 kbps") {
		t.Fatal("expected a catalog estimate before probing")
	}
	s.sourceInfo = playback.SourceInfo{Codec: "aac", Bitrate: 127956, SampleRate: 44100, Channels: 2}
	tt.Frame()
	if !tt.HasText("AAC 128 kbps") || tt.HasText("参考 320 kbps") {
		t.Fatal("player did not replace the catalog estimate with the selected stream")
	}
	s.lyricOpen = true
	tt.Frame()
	if !tt.HasText("音源 AAC 128 kbps · 44.1 kHz · 2 声道") {
		t.Fatal("song details did not show the source format")
	}
	s.stop()
	if sourceDetails(s.sourceInfo) != "" || s.results[0].Bitrate != 320 {
		t.Fatal("playback metadata leaked into the library")
	}
}

func TestMissingSourceBitrate(t *testing.T) {
	info := playback.SourceInfo{Codec: "flac", SampleRate: 96000, Channels: 2}
	if text := sourceDetails(info); text != "音源 FLAC · 96 kHz · 2 声道" {
		t.Fatalf("unexpected label: %s", text)
	}
}
