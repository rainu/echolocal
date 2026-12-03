package filepicker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Source supplies one virtual, read-only location. Paths are opaque browser
// identifiers, not OS paths. List returns direct children; the browser applies
// the same visibility, metadata, sorting and pagination rules as local storage.
// Preview produces only a bounded, transient pinned copy, never a playback copy.
type Source interface {
	Location() Location
	Available() bool
	List(context.Context, string) ([]Entry, error)
	Preview(context.Context, string, int64) (*os.File, error)
}

const MaxEntries = maxEntries

func (b *Browser) Remote(name string) bool {
	if b.options.Source == nil || !b.valid(name) {
		return false
	}
	root := b.options.Source.Location().Path
	return root != "" && (name == root || strings.HasPrefix(name, root+"/"))
}

func (b *Browser) navigateSource(name string) error {
	ctx := b.options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	items, err := b.options.Source.List(ctx, name)
	if err != nil {
		b.Err = err
		return err
	}
	if len(items) > maxEntries {
		b.Err = ErrLimit
		return b.Err
	}
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		if ctx.Err() != nil {
			b.Err = ErrUnavailable
			return b.Err
		}
		// Never trust a source-supplied path, separator or parent entry.
		if item.Name == "" || item.Name == "." || item.Name == ".." ||
			strings.ContainsAny(item.Name, "/\\") {
			continue
		}
		item.Path = filepath.Join(name, item.Name)
		if !b.Remote(item.Path) || !b.valid(item.Path) ||
			!item.Directory && (b.options.Directory || !b.accepts(item.Path)) {
			continue
		}
		item.Type = strings.ToLower(filepath.Ext(item.Name))
		entries = append(entries, item)
	}
	Sort(entries, b.options.Sort, b.options.Descending)
	b.Current, b.Selected, b.Entries, b.Offset = name, "", entries, 0
	return nil
}

// Preview never allows a virtual path to fall through to the local filesystem.
func (b *Browser) Preview(ctx context.Context, name string, limit int64) (*os.File, error) {
	if b.Remote(name) {
		if !b.accepts(name) {
			return nil, ErrUnavailable
		}
		return b.options.Source.Preview(ctx, name, limit)
	}
	return b.Open(name)
}
