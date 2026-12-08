//go:build !board_biscuit

package filesapp

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/config"
	browser "github.com/ygelfand/echolocal/internal/filepicker"
)

type preferences struct {
	mu sync.Mutex
	p  config.Files
}

func (p *preferences) Read() config.Files { p.mu.Lock(); defer p.mu.Unlock(); return p.p }
func (p *preferences) Update(f func(*config.Files)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(&p.p)
	return nil
}
func settled(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		busy := a.busy
		a.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("navigation did not settle")
}
func shape(l *gui.Layout, id string) *gui.Shape {
	if l.Shape != nil && l.Shape.ID == id {
		return l.Shape
	}
	for i := range l.Children {
		if s := shape(&l.Children[i], id); s != nil {
			return s
		}
	}
	return nil
}
func TestFilesLayoutsControlsPagingAndPersistence(t *testing.T) {
	old := say.Chosen()
	defer say.Use(old)
	for _, lang := range []string{"en", "de"} {
		say.Use(lang)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
			for _, view := range []string{"list", "grid"} {
				t.Run(fmt.Sprintf("%s-%dx%d-%s", lang, size[0], size[1], view), func(t *testing.T) {
					root := t.TempDir()
					for i := 0; i < 90; i++ {
						os.WriteFile(
							filepath.Join(
								root,
								fmt.Sprintf("%03d-%s.txt", i, strings.Repeat("long name ", 18)),
							),
							nil,
							0600,
						)
					}
					stack := shell.New()
					defer stack.Close()
					prefs := &preferences{p: config.Files{View: view, Tile: 192, Sort: "name"}}
					a := New(
						Options{
							Shell:       stack,
							Locations:   []browser.Location{{Label: "User files", Path: root}},
							Preferences: prefs,
						},
					)
					stack.Push(a)
					a.Navigate(root)
					settled(t, a)
					w := gui.NewWindow(
						gui.WindowCfg{State: new(int), Width: size[0], Height: size[1]},
					)
					w.SetView(a.Build)
					tree := w.TestRender(nil)
					get := func(id string) *gui.Shape {
						s := shape(tree, id)
						if s == nil {
							t.Fatal("missing", id)
						}
						return s
					}
					for _, id := range []string{"files-parent", "files-refresh", "files-view", "files-size", "files-close", "files-sort", "files-direction", "files-hidden", "files-previous", "files-next"} {
						s := get(id)
						if s.X < 0 || s.Y < 0 || s.X+s.Width > float32(size[0])+.5 ||
							s.Y+s.Height > float32(size[1])+.5 ||
							s.Height < 48 {
							t.Fatal("inaccessible", id, s)
						}
					}
					if close := get("files-close"); close.X+close.Width < float32(size[0]-25) {
						t.Fatal("close is not at right edge", close)
					}
					fallback := get("files-entry-0-fallback")
					minimum := float32(50)
					if view == "grid" {
						minimum = 150
					}
					if fallback.Height < minimum {
						t.Fatal("fallback artwork too small", fallback.Height)
					}
					indicator := get("files-page-indicator")
					if center := indicator.X + indicator.Width/2; center < float32(size[0])/2-10 ||
						center > float32(size[0])/2+10 {
						t.Fatal("page indicator not centered", center)
					}
					a.mu.Lock()
					gen := a.generation
					offset := a.offset
					a.mu.Unlock()
					listID := fmt.Sprintf("files-list-%d-%d", gen, offset)
					s := get(listID)
					if !s.Scrollable || s.Height < 100 {
						t.Fatal("unusable list", s)
					}
					bottom := get("files-next").Y
					ids := w.ResolveID(listID)
					if len(ids) != 1 {
						t.Fatal("scroll ID", ids)
					}
					if e := w.TestScroll(ids[0], 0, -100); e != nil {
						t.Fatal(e)
					}
					tree = w.TestRender(nil)
					if get("files-next").Y != bottom {
						t.Fatal("footer scrolled")
					}
					for _, id := range []string{"files-view", "files-sort", "files-direction", "files-hidden", "files-size"} {
						ids := w.ResolveID(id)
						if len(ids) != 1 {
							t.Fatal("control ID", id)
						}
						if e := w.TestClick(ids[0]); e != nil {
							t.Fatal(e)
						}
						settled(t, a)
						tree = w.TestRender(nil)
					}
					a.page(1)
					a.mu.Lock()
					if a.offset != 64 {
						t.Fatal("paging")
					}
					a.mu.Unlock()
					a.preference(
						func(p *config.Files) { p.Hidden = true; p.Descending = true; p.Sort = "type"; p.Tile = 256 },
					)
					settled(t, a)
					if got := prefs.Read(); !got.Hidden || !got.Descending || got.Sort != "type" ||
						got.Tile != 256 {
						t.Fatal("preferences", got)
					}
					a.Parent()
					settled(t, a)
					a.mu.Lock()
					current := a.b.Current
					a.mu.Unlock()
					if current != "" {
						t.Fatal("parent escaped root", current)
					}
					a.Navigate(filepath.Join(root, "missing"))
					settled(t, a)
					a.mu.Lock()
					notice := a.note
					a.mu.Unlock()
					if notice == "" {
						t.Fatal("unreadable state")
					}
				})
			}
		}
	}
}
func TestUnsupportedOpenAndBackNeverChangesPickerSettings(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "unsupported.txt")
	os.WriteFile(name, []byte("fixture"), 0600)
	stack := shell.New()
	defer stack.Close()
	prefs := &preferences{}
	a := New(
		Options{
			Shell:       stack,
			Locations:   []browser.Location{{Label: "files", Path: root}},
			Preferences: prefs,
		},
	)
	stack.Push(a)
	a.Navigate(root)
	settled(t, a)
	a.mu.Lock()
	entry := a.b.Entries[0]
	a.mu.Unlock()
	a.open(entry)
	settled(t, a)
	a.mu.Lock()
	note := a.note
	a.mu.Unlock()
	if note == "" {
		t.Fatal("unsupported state")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.b.Current != root {
		t.Fatal("lost folder")
	}
}

func TestHiddenFolderVisibilityAndCoveredViewerLifecycle(t *testing.T) {
	root := t.TempDir()
	hidden := filepath.Join(root, ".photos")
	os.Mkdir(hidden, 0700)
	stack := shell.New()
	prefs := &preferences{p: config.Files{Hidden: true}}
	a := New(
		Options{
			Shell:       stack,
			Locations:   []browser.Location{{Label: "files", Path: root}},
			Preferences: prefs,
		},
	)
	stack.Push(a)
	a.Navigate(hidden)
	settled(t, a)
	cover := &shell.Page{Title: "native video"}
	stack.Push(cover)
	a.mu.Lock()
	b := a.b
	a.mu.Unlock()
	if b == nil || b.Current != hidden {
		t.Fatal("cover discarded browser or stopped owned viewer")
	}
	stack.Pop()
	a.preference(func(p *config.Files) { p.Hidden = false })
	settled(t, a)
	a.mu.Lock()
	current := a.b.Current
	a.mu.Unlock()
	if current != "" {
		t.Fatal("hidden folder survived toggle", current)
	}
	stack.Push(cover)
	stack.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.b != nil || a.session != nil {
		t.Fatal("covered app leaked after stack close")
	}
}

// A file handoff covers Files, never replaces it with a private viewer.
func TestMediaHandoffReturnsToSameFolderAndPage(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 90; i++ {
		os.WriteFile(filepath.Join(root, fmt.Sprintf("%03d.mp3", i)), []byte("fixture"), 0600)
	}
	stack := shell.New()
	defer stack.Close()
	cover := &shell.Page{Title: "existing media app"}
	closed := make(chan struct{}, 1)
	a := New(
		Options{
			Shell:       stack,
			Locations:   []browser.Location{{Label: "files", Path: root}},
			Preferences: &preferences{},
			Open: func(ctx context.Context, f *os.File, name string) (io.Closer, error) {
				defer f.Close()
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				data, err := io.ReadAll(f)
				if err != nil || string(data) != "fixture" {
					return nil, fmt.Errorf("not pinned fixture")
				}
				stack.Push(cover)
				return closeFunc(func() error { closed <- struct{}{}; return nil }), nil
			},
		},
	)
	stack.Push(a)
	a.Navigate(root)
	settled(t, a)
	a.page(1)
	a.mu.Lock()
	entry := a.b.Entries[64]
	a.mu.Unlock()
	a.open(entry)
	settled(t, a)
	if stack.Top() != cover {
		t.Fatal("did not launch media app")
	}
	stack.Pop()
	if stack.Top() != a {
		t.Fatal("did not return to Files")
	}
	a.mu.Lock()
	current, offset := a.b.Current, a.offset
	a.mu.Unlock()
	if current != root || offset != 64 {
		t.Fatal("lost browser position", current, offset)
	}
	select {
	case <-closed:
	default:
		t.Fatal("media resource not released")
	}
	w := gui.NewWindow(gui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	w.SetView(a.Build)
	if shape(w.TestRender(nil), "files-viewer") != nil {
		t.Fatal("embedded viewer survived")
	}
}

type closeFunc func() error

func (f closeFunc) Close() error { return f() }

type remoteFixture struct {
	mu      sync.Mutex
	fail    bool
	block   chan struct{}
	started chan struct{}
	entries []browser.Entry
}

func (s *remoteFixture) Location() browser.Location {
	return browser.Location{Label: "SMB share", Path: "/@smb"}
}
func (*remoteFixture) Available() bool { return true }
func (s *remoteFixture) List(ctx context.Context, _ string) ([]browser.Entry, error) {
	s.mu.Lock()
	fail, block, started := s.fail, s.block, s.started
	s.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if fail {
		return nil, fmt.Errorf("offline")
	}
	return s.entries, nil
}
func (*remoteFixture) Preview(context.Context, string, int64) (*os.File, error) {
	return nil, browser.ErrUnavailable
}
func TestNetworkSourceUsesSameControlsAndCanLeaveSlowOrFailedScan(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "local.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	source := &remoteFixture{
		entries: []browser.Entry{
			{Name: "folder", Directory: true},
			{Name: "movie.mp4", Size: 9},
			{Name: "sound.mp3"},
			{Name: "unsupported.txt"},
		},
	}
	stack := shell.New()
	defer stack.Close()
	opened := make(chan browser.Entry, 1)
	a := New(
		Options{
			Shell:       stack,
			Locations:   []browser.Location{{Label: "Local", Path: root}},
			Source:      source,
			Preferences: &preferences{},
			OpenRemote: func(_ context.Context, e browser.Entry) (io.Closer, error) {
				opened <- e
				return closeFunc(func() error { return nil }), nil
			},
		},
	)
	stack.Push(a)
	settled(t, a)
	a.Navigate("/@smb")
	settled(t, a)
	w := gui.NewWindow(gui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	w.SetView(a.Build)
	tree := w.TestRender(nil)
	for _, id := range []string{"files-view", "files-sort", "files-entry-0", "files-direction", "files-refresh", "files-parent"} {
		if shape(tree, id) == nil {
			t.Fatal("missing shared network control", id)
		}
	}
	a.mu.Lock()
	entry := a.b.Entries[1]
	a.mu.Unlock()
	a.open(entry)
	settled(t, a)
	select {
	case e := <-opened:
		if e.Path != "/@smb/movie.mp4" {
			t.Fatal("wrong remote file")
		}
	default:
		t.Fatal("network open not handed off")
	}
	a.Parent()
	settled(t, a)
	a.mu.Lock()
	current := a.b.Current
	a.mu.Unlock()
	if current != "" {
		t.Fatal("network parent escaped")
	}
	source.mu.Lock()
	source.fail = true
	source.mu.Unlock()
	a.Navigate("/@smb")
	settled(t, a)
	a.mu.Lock()
	note := a.note
	retry := a.retry
	a.mu.Unlock()
	if note == "" || retry != "/@smb" {
		t.Fatal("network failure not retryable")
	}
	source.mu.Lock()
	source.fail = false
	source.mu.Unlock()
	a.Refresh()
	settled(t, a)
	a.mu.Lock()
	current = a.b.Current
	a.mu.Unlock()
	if current != "/@smb" {
		t.Fatal("refresh did not retry failed location")
	}
	source.mu.Lock()
	source.block = make(chan struct{})
	source.started = make(chan struct{}, 1)
	started := source.started
	source.mu.Unlock()
	a.Navigate("/@smb/folder")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("network scan not started")
	}
	a.Navigate(root)
	settled(t, a)
	a.mu.Lock()
	current = a.b.Current
	a.mu.Unlock()
	if current != root {
		t.Fatal("slow network blocked local browsing")
	}
}

func TestVideoContainersReachExistingPlayer(t *testing.T) {
	// Container admission is not codec validation. The existing player and its
	// optional native fallback, not the browser, decide whether bytes can play.
	for _, ext := range []string{".mp4", ".webm", ".mkv", ".avi", ".mov", ".m4v", ".3gp", ".wmv", ".asf", ".flv", ".mpg", ".mpeg", ".vob", ".ts", ".mts", ".m2ts", ".ogv"} {
		for _, remote := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/remote=%t", ext, remote), func(t *testing.T) {
				name := "Synthetic video" + strings.ToUpper(ext)
				root := t.TempDir()
				if err := os.WriteFile(
					filepath.Join(root, name),
					[]byte("fixture"),
					0600,
				); err != nil {
					t.Fatal(err)
				}
				stack := shell.New()
				defer stack.Close()
				cover := &shell.Page{Title: "existing video player"}
				opened := make(chan string, 1)
				closed := make(chan struct{}, 1)
				handoff := func(ctx context.Context, got string) (io.Closer, error) {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					opened <- got
					stack.Push(cover)
					return closeFunc(func() error { closed <- struct{}{}; return nil }), nil
				}
				a := New(Options{
					Shell: stack, Preferences: &preferences{},
					Locations: []browser.Location{{Label: "Local", Path: root}},
					Source:    &remoteFixture{entries: []browser.Entry{{Name: name, Size: 7}}},
					Open: func(ctx context.Context, f *os.File, got string) (io.Closer, error) {
						defer f.Close()
						data, err := io.ReadAll(f)
						if err != nil || string(data) != "fixture" {
							return nil, fmt.Errorf("unpinned fixture")
						}
						return handoff(ctx, got)
					},
					OpenRemote: func(ctx context.Context, e browser.Entry) (io.Closer, error) {
						if e.Path != "/@smb/"+name {
							return nil, fmt.Errorf("wrong selected URL")
						}
						return handoff(ctx, e.Name)
					},
				})
				stack.Push(a)
				location := root
				if remote {
					location = "/@smb"
				}
				a.Navigate(location)
				settled(t, a)
				a.mu.Lock()
				entry := a.b.Entries[0]
				a.mu.Unlock()
				a.open(entry)
				settled(t, a)
				select {
				case got := <-opened:
					if got != name {
						t.Fatal("wrong media handoff")
					}
				default:
					t.Fatal("browser rejected a player-supported container")
				}
				if stack.Top() != cover {
					t.Fatal("player did not cover Files")
				}
				stack.Pop()
				select {
				case <-closed:
				default:
					t.Fatal("player not released on return")
				}
				a.mu.Lock()
				current := a.b.Current
				a.mu.Unlock()
				if stack.Top() != a || current != location {
					t.Fatal("lost browser location")
				}
			})
		}
	}
}
