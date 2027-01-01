//go:build !js

package tokens

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var incomplete = errors.New("incomplete token history")

func (x *Index) scan(ctx context.Context, s Source) error {
	if !filepath.IsAbs(s.Path) {
		return incomplete
	}
	root, err := os.OpenRoot(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	type item struct {
		name  string
		stamp time.Time
		size  int64
	}
	var files []item
	partial := false
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			partial = true
			return nil
		}
		if d.IsDir() {
			if s.Kind == "opencode" && name != "." || strings.Count(name, "/") > 14 {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if s.Kind == "opencode" {
			if !strings.HasSuffix(name, ".db") || (!strings.HasPrefix(name, "opencode-") && name != "opencode.db") {
				return nil
			}
		} else if !strings.HasSuffix(name, ".jsonl") || s.Kind == "muse" && d.Name() != "session.jsonl" || s.Kind == "pi" && (strings.HasPrefix(d.Name(), "preview-") || d.Name() == "probe.jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			partial = true
			return nil
		}
		if info.ModTime().After(time.Now().AddDate(0, 0, -Days-2)) {
			files = append(files, item{name, info.ModTime(), info.Size()})
		}
		if len(files) >= 100000 {
			partial = true
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return err
	}
	slices.SortStableFunc(files, func(a, b item) int { return b.stamp.Compare(a.stamp) })
	for _, f := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		path := filepath.Join(s.Path, f.name)
		if s.Kind == "opencode" {
			err = x.openCode(ctx, path, s.Agent)
		} else {
			key := ID(s.Agent, path)
			var cp checkpoint
			cp, err = x.load(ctx, key)
			if err == nil && cp.Pos == f.size && cp.Modified == f.stamp.UnixNano() {
				continue
			}
			if err == nil {
				err = x.readFile(ctx, root, filepath.FromSlash(f.name), s, key, cp)
			}
		}
		if err != nil {
			partial = true
		}
	}
	if partial {
		return incomplete
	}
	return nil
}
func anchor(f *os.File, pos int64) string {
	b := make([]byte, min(pos, 128))
	if _, err := f.ReadAt(b, pos-int64(len(b))); err != nil {
		return ""
	}
	return ID(string(b))
}
func (x *Index) readFile(ctx context.Context, root *os.Root, name string, s Source, key string, cp checkpoint) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return incomplete
	}
	if cp.Pos <= 0 || cp.Pos > info.Size() || cp.Anchor == "" || anchor(f, cp.Pos) != cp.Anchor {
		id := strings.TrimSuffix(filepath.Base(name), ".jsonl")
		if s.Kind == "muse" {
			id = filepath.Base(filepath.Dir(name))
		} else if s.Kind == "pi" {
			id = filepath.Join(s.Path, name)
		}
		cp = checkpoint{Session: ID(id)}
	}
	if _, err = f.Seek(cp.Pos, 0); err != nil {
		return err
	}
	cp.Modified = info.ModTime().UnixNano()
	r := bufio.NewReaderSize(io.LimitReader(f, info.Size()-cp.Pos), 64<<10)
	var batch []event
	start := cp.Pos
	flush := func() error {
		if cp.Pos == start {
			return nil
		}
		cp.Anchor = anchor(f, cp.Pos)
		if cp.Anchor == "" {
			return incomplete
		}
		if err := x.commit(ctx, key, cp, s.Agent, batch); err != nil {
			return err
		}
		start = cp.Pos
		batch = batch[:0]
		return nil
	}
	var line []byte
	var n int64
	partial := false
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		piece, err := r.ReadSlice('\n')
		n += int64(len(piece))
		if n <= 4<<20 {
			line = append(line, piece...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err == io.EOF {
			break
		} // retry an unfinished record at the same offset
		if err != nil {
			return err
		}
		if n <= 4<<20 {
			e, ok := cp.parse(s.Kind, line)
			if !ok {
				partial = true
			}
			if e.Valid() {
				batch = append(batch, e)
			}
		} else {
			partial = true
		}
		cp.Pos += n
		n = 0
		line = line[:0]
		if len(batch) >= 128 || cp.Pos-start >= 8<<20 {
			if err = flush(); err != nil {
				return err
			}
		}
	}
	if err = flush(); err != nil {
		return err
	}
	if partial {
		return incomplete
	}
	return nil
}
