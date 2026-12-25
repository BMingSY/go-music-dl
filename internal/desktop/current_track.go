package desktop

import (
	"github.com/BMingSY/go-music-dl/internal/library"
	"github.com/egoist/mygo/ui"
)

func trackIndex(tracks []library.Track, key string) int {
	for i, track := range tracks {
		if track.Key() == key {
			return i
		}
	}
	return -1
}

func (s *app) showsSongs() bool {
	if s.page != "library" {
		return s.page != "playlists"
	}
	return len(s.collections) == 0 && s.collectionKind != "recommend" && s.collectionKind != "mine" && s.collectionKind != "ranks"
}

func (s *app) locateCurrentTrack() {
	if s.current == nil {
		return
	}
	s.cancelBrowse()
	key := s.current.Key()
	tracks := s.shownTracks()
	index := trackIndex(tracks, key)
	if !s.showsSongs() || index < 0 {
		s.page = "queue"
		s.collections = nil
		s.currentCollection = nil
		s.collectionTitle = ""
		s.collectionKind = ""
		tracks = s.shownTracks()
		index = trackIndex(tracks, key)
	}
	if index < 0 {
		return
	}
	pageSize := s.pageSize()
	s.pageNumber = index/pageSize + 1
	s.toolsOpen = false
	s.songMenuOpen = false
	s.queueOpen = false
	// Row zero holds the search and list controls.
	s.scroll = ui.ScrollState{}
	s.list.ScrollTo(1+index%pageSize, ui.Center)
}
