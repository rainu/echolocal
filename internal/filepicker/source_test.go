package filepicker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type testSource struct {
	entries []Entry
	err     error
	enabled bool
	calls   int
}

func (s *testSource) Location() Location { return Location{"Network files", "/@network"} }
func (s *testSource) Available() bool    { return s.enabled }
func (s *testSource) List(ctx context.Context, name string) ([]Entry, error) {
	s.calls++
	return s.entries, s.err
}
func (s *testSource) Preview(context.Context, string, int64) (*os.File, error) {
	return nil, ErrUnavailable
}
func TestSourceSharesBrowserPolicyAndLocalFallback(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "local.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	source := &testSource{enabled: true, entries: []Entry{
		{Name: "z.mp4", Size: 9}, {Name: "a.mp4", Size: 2}, {Name: "folder", Directory: true},
		{Name: ".hidden.mp4"}, {Name: "credentials.json"}, {Name: "../escape"}, {Name: ".."},
		{Name: "/outside"}, {Name: "back\\slash"}, {Name: "secret.pem"}, {Name: ".env"},
	}}
	b := New(Options{Locations: []Location{{"Local", root}}, Source: source, Sort: "size"})
	if len(b.Locations()) != 2 {
		t.Fatal("missing source")
	}
	if err := b.Navigate("/@network"); err != nil {
		t.Fatal(err)
	}
	if len(b.Entries) != 3 || b.Entries[0].Name != "folder" || b.Entries[1].Name != "a.mp4" {
		t.Fatal("policy/sort", b.Entries)
	}
	if b.ParentPath() != "" {
		t.Fatal("source root escaped")
	}
	if err := b.Navigate("/@network/folder"); err != nil {
		t.Fatal(err)
	}
	if b.ParentPath() != "/@network" {
		t.Fatal("parent")
	}
	if _, err := b.Open("/@network/a.mp4"); err == nil {
		t.Fatal("virtual file fell through to local")
	}
	source.err = errors.New("offline")
	if b.Navigate("/@network") == nil || b.Current != "/@network/folder" {
		t.Fatal("failed scan discarded folder")
	}
	if err := b.Navigate(root); err != nil || len(b.Entries) != 1 {
		t.Fatal("local browsing broken")
	}
	calls := source.calls
	for _, p := range []string{"/@network/../outside", "/@network/.ssh", "/@network/folder//child", "/@network-old"} {
		if b.Navigate(p) == nil {
			t.Fatal("accepted escape", p)
		}
	}
	if source.calls != calls {
		t.Fatal("invalid path reached source")
	}
	source.enabled = false
	if len(b.Locations()) != 1 {
		t.Fatal("disabled source visible")
	}
	picker := New(Options{Locations: []Location{{"Local", root}}})
	if picker.Allowed("/@network") || picker.Navigate("/@network") == nil {
		t.Fatal("picker gained network source")
	}
}
func TestSourceHiddenFilteringBoundsAndCancellation(t *testing.T) {
	s := &testSource{
		enabled: true,
		entries: []Entry{
			{Name: ".hidden.mp4"},
			{Name: ".ssh", Directory: true},
			{Name: "photo.jpg"},
		},
	}
	b := New(Options{Source: s, ShowHidden: true, Extensions: []string{".mp4"}})
	if b.Navigate("/@network") != nil || len(b.Entries) != 1 || b.Entries[0].Name != ".hidden.mp4" {
		t.Fatal("visibility/extension policy", b.Entries)
	}
	s.entries = make([]Entry, MaxEntries+1)
	if !errors.Is(b.Navigate("/@network"), ErrLimit) {
		t.Fatal("unbounded source")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b = New(Options{Source: s, Context: ctx})
	s.entries = []Entry{{Name: "file.mp4"}}
	if b.Navigate("/@network") == nil {
		t.Fatal("cancelled scan published")
	}
}
