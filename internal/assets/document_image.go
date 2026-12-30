package assets

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/pkg/filelink"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Only an image in the verified Markdown export can authorize a sibling
// file. A normal link, a code example or a controller-supplied path cannot.
func referencesImage(ctx context.Context, data []byte, source string) bool {
	tree := goldmark.DefaultParser().Parse(text.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF"))))
	found := false
	_ = ast.Walk(tree, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if ctx.Err() != nil {
			return ast.WalkStop, ctx.Err()
		}
		if im, ok := n.(*ast.Image); entering && ok && string(im.Destination) == source {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

func (s *Store) resolveDocumentImage(ctx context.Context, scope, id, source string) (*provider.Attachment, error) {
	name := filelink.DocumentImage(source)
	if name == "" {
		return nil, nil
	}
	doc, err := s.load(scope, id)
	if err != nil {
		return nil, err
	}
	if doc.File == nil || doc.Meta.Kind != "file" || !filelink.IsMarkdown(doc.Meta.Name) || doc.Meta.Size > filelink.MaxDocumentBytes {
		return nil, nil
	}
	// Pin both reads to the same directory, under the original export root.
	root, err := os.OpenRoot(doc.File.Root)
	if err != nil {
		return nil, errExportChanged
	}
	defer root.Close()
	dir, err := root.OpenRoot(filepath.Dir(doc.File.Path))
	if err != nil {
		return nil, errExportChanged
	}
	defer dir.Close()
	filename := filepath.Base(doc.File.Path)
	info, err := dir.Stat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Size() != doc.Meta.Size {
		return nil, errExportChanged
	}
	md, err := dir.Open(filename)
	if err != nil {
		return nil, errExportChanged
	}
	defer md.Close()
	data, err := io.ReadAll(io.LimitReader(md, doc.Meta.Size+1))
	if err != nil || Hash(data) != doc.Meta.SHA256 {
		return nil, errExportChanged
	}
	if !referencesImage(ctx, data, source) {
		return nil, ctx.Err()
	}
	info, err = dir.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > filelink.MaxDocumentImageBytes {
		return nil, nil
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) || opened.Size() > filelink.MaxDocumentImageBytes {
		return nil, nil
	}
	r := record{Scope: scope, Meta: provider.Attachment{Kind: "image", Name: safeName(name), State: "ready", Inline: true, Source: source}}
	if err := s.indexFile(ctx, &r, f, dir.Name(), name); err != nil {
		return nil, ctx.Err()
	}
	if !r.Meta.Thumbnail || r.Meta.Size > filelink.MaxDocumentImageBytes {
		return nil, nil
	}
	r.Meta.ID = referenceID(scope, "document/"+id+"/"+digest(source)+"/"+r.Meta.SHA256)
	if err := s.archive(r); err != nil {
		return nil, err
	}
	return &r.Meta, nil
}
