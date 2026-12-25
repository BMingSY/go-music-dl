package desktop

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/BMingSY/go-music-dl/internal/library"
	"github.com/egoist/mygo/ui"
	"github.com/guohuiyuan/music-lib/model"
)

func songListFixture(size int) *app {
	s := newApp(context.Background(), library.Config{PageSize: size}, "")
	for i := 0; i < 2*size; i++ {
		s.results = append(s.results, library.Track{Song: model.Song{ID: fmt.Sprint(i), Source: "netease", Name: fmt.Sprintf("列表测试 %04d", i), Artist: "测试作者", Album: "列表测试", Duration: 210, Bitrate: 320}})
	}
	return s
}

func BenchmarkSongList(b *testing.B) {
	for _, size := range []int{30, 500} {
		b.Run(fmt.Sprintf("Scroll%d", size), func(b *testing.B) {
			s := songListFixture(size)
			tt := ui.NewTester(s.view, 1200, 820)
			tt.Scroll(600, 400, 0, 700)
			b.ReportAllocs()
			for b.Loop() {
				tt.Scroll(600, 400, 0, 48)
				tt.Scroll(600, 400, 0, -48)
			}
		})
	}
	b.Run("Resize", func(b *testing.B) {
		s := songListFixture(30)
		tt := ui.NewTester(s.view, 1200, 820)
		w := 1200
		b.ReportAllocs()
		for b.Loop() {
			w = 2401 - w
			tt.SetSize(w, 820)
		}
	})
}

func TestVirtualSongListScrollPageAndSelect(t *testing.T) {
	s := songListFixture(500)
	s.batch = true
	tt := ui.NewTester(s.view, 1200, 820)
	if _, found := tt.Find("歌曲 列表测试 0499"); found {
		t.Fatal("built the whole page before scrolling")
	}
	tt.Scroll(600, 400, 0, 1e6)
	tt.Advance(time.Second)
	if err := tt.Click("选择 列表测试 0499"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("选择 列表测试 0500"); err != nil {
		t.Fatal(err)
	}
	if selected := s.selectedTracks(); len(selected) != 2 || selected[0].ID != "499" || selected[1].ID != "500" {
		t.Fatalf("selection lost across pages: %v", selected)
	}
	tt.SetSize(940, 620)
	tt.Key(0, ui.KeyPageUp)
	tt.Advance(time.Second)
	if r, found := tt.Find("歌曲 列表测试 0000"); !found || r.Y < 0 || r.Y+r.H > 620 {
		t.Fatalf("first card not visible after page up: %+v", r)
	}
	tt.Scroll(600, 400, 0, 1e6)
	tt.Advance(time.Second)
	if err := tt.Click("回到顶部"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if s.scroll.Y > 1 {
		t.Fatalf("scroll did not return to top, y=%f", s.scroll.Y)
	}
}

func BenchmarkSortedResults(b *testing.B) {
	s := songListFixture(2500)
	s.sortMode = "duration"
	for i := range s.results {
		s.results[i].Duration = (i * 317) % 521
	}
	s.shownTracks()
	b.ReportAllocs()
	for b.Loop() {
		s.shownTracks()
	}
}

func TestSortedTracksRefreshOnListAndOrderChanges(t *testing.T) {
	s := songListFixture(30)
	s.sortMode = "duration"
	s.results[2].Duration = 10
	s.results[1].Duration = 20
	first := s.shownTracks()
	if first[0].ID != "2" || s.results[0].ID != "0" {
		t.Fatal("sort failed or changed original order")
	}
	if &s.shownTracks()[0] != &first[0] {
		t.Fatal("unchanged list was sorted again")
	}
	s.sortReverse = true
	if s.shownTracks()[0].ID != "0" {
		t.Fatal("descending sort did not preserve order of equal items")
	}
	s.page = "queue"
	s.queue = append([]library.Track(nil), s.results...)
	s.queue[3].Duration = 500
	if s.shownTracks()[0].ID != "3" {
		t.Fatal("different list reused old sort order")
	}
	s.queue = s.queue[:2]
	if len(s.shownTracks()) != 2 {
		t.Fatal("shorter list reused removed tracks")
	}
	s.sortMode = "name"
	if s.shownTracks()[0].ID != "1" {
		t.Fatal("sort mode was not refreshed")
	}
}

func TestTickSkipsIdleWindow(t *testing.T) {
	s := songListFixture(30)
	if s.tick() {
		t.Fatal("idle window requested a new frame")
	}
}
