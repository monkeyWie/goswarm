package hubui

import (
	"bytes"
	"context"
	"image"
	"io"
	"net/url"
	"os"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/monkeyWie/goswarm/pkg/filelink"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func readDocumentImage(dir, name string) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > filelink.MaxDocumentImageBytes {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, filelink.MaxDocumentImageBytes+1))
	if err != nil || len(b) > filelink.MaxDocumentImageBytes {
		return nil
	}
	return b
}

func (s *State) resolveDocumentImage(ctx context.Context, target, provider, session, document, source string) []byte {
	v, err := rpc(ctx, s.api, target, provider, session, "attachment.resolve", Object{
		"params": Object{"document": document, "source": source}, "fresh": true,
	})
	a := object(v)
	if err != nil || str(a, "source") != source || str(a, "id") == "" || str(a, "kind") != "image" ||
		number(a, "size") <= 0 || number(a, "size") > filelink.MaxDocumentImageBytes {
		return nil
	}
	b, err := s.attachmentBytes(ctx, target, provider, session, a, false)
	if err != nil {
		return nil
	}
	return b
}

type documentPhoto struct {
	data  []byte
	size  image.Config
	limit int
}

var documentImageSlots = make(chan struct{}, 3)

func (s *State) documentImage(cx *core.Scope, im textview.Image, dir, target, provider, session, document string) core.Node {
	if u, err := url.Parse(im.Src); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return core.Image{Source: core.Src(u.String()), Label: im.Alt, ResizeMode: core.Contain, Style: core.Style{MaxWidth: core.Pct(100)}}
	}
	l := locales.For(cx)
	alt := choose(im.Alt != "", im.Alt, l.ImageUnavailable())
	name := filelink.DocumentImage(im.Src)
	if name == "" || (dir == "" && document == "") {
		return label(cx, alt, 13, true)
	}
	retry := core.NewSignal(cx, 0)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		retry.Get()
		ctx := cx.Context()
		result := core.NewSignal[*documentPhoto](cx, nil)
		go func() {
			select {
			case documentImageSlots <- struct{}{}:
				defer func() { <-documentImageSlots }()
			case <-ctx.Done():
				return
			}
			if ctx.Err() != nil {
				return
			}
			var b []byte
			if dir != "" {
				b = readDocumentImage(dir, name)
			} else {
				b = s.resolveDocumentImage(ctx, target, provider, session, document, im.Src)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
			photo := &documentPhoto{}
			if err == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width) <= 24_000_000/int64(cfg.Height) {
				photo = &documentPhoto{data: b, size: cfg, limit: gifDecodeLimit(b)}
			}
			cx.Post(func() {
				if ctx.Err() == nil {
					result.Set(photo)
				}
			})
		}()
		return core.Dynamic(func(cx *core.Scope) core.Node {
			p := result.Get()
			if p == nil {
				return row(actionSpinner(cx, "document-image-loading", l.ResolvingImage(), false, 16))
			}
			if len(p.data) == 0 {
				return core.View{Style: core.Style{Gap: 4, AlignItems: core.AlignStart}, Children: []core.Node{
					label(cx, alt, 13, true), button(cx, "document-image-retry", l.PreviewRetry(), lucide.RotateCcw, "outline", func() { retry.Update(func(n int) int { return n + 1 }) }),
				}}
			}
			style := core.Style{Width: im.Width, Height: im.Height, MaxWidth: core.Pct(100), AlignSelf: core.AlignStart, AspectRatio: float32(p.size.Width) / float32(p.size.Height)}
			if im.Width.IsAuto() && im.Height.IsAuto() {
				style.Width, style.MaxWidth = core.Pct(100), core.Pt(core.Points(p.size.Width))
			}
			return core.Image{TestID: "document-image", Label: alt, Source: core.ImageSource{Data: p.data}, ResizeMode: core.Contain, MaxPixels: p.limit, Style: style,
				OnError: func(error) {
					if ctx.Err() == nil {
						result.Set(&documentPhoto{})
					}
				},
			}
		})
	})
}
