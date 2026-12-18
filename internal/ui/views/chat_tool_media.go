package views

import (
	"encoding/base64"
	"fmt"
	"strings"

	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolImageBitmap is a decoded tool picture sized to fit the timeline.
type toolImageBitmap struct {
	bitmap *ui.Bitmap
	width  float32
	height float32
}

// toolImageCache keeps decoded tool pictures so rebuilds do not decode them again.
var (
	toolImageCache  = map[string]toolImageBitmap{}
	toolImageFailed = map[string]bool{}
)

// toolReadExtras draws loaded instruction paths and returned pictures under a tool row.
func toolReadExtras(host ChatHost, convID uint64, part *viewmodel.Part) {
	if len(part.Loaded) > 0 && part.Status != viewmodel.PartError && part.Error == "" {
		loadedPathsRow(host, convID, part.Loaded)
	}
	images := toolImageURIs(part)
	if len(images) == 0 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(4, 0, 0, 0), s.Wrap(true)).Children(func() {
		for i, uri := range images {
			entry, ok := decodeToolImage(uri)
			if !ok {
				continue
			}
			img := ui.Image(entry.bitmap)
			img.Fit(ui.Contain)
			img.Style(
				s.Width(entry.width), s.Height(entry.height), s.Radius(6),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
			).Label(imageLabel(host.Text().ImageLabel(), i, len(images)))
		}
	})
}

// loadedPathsRow shows the instruction files a read call brought into context.
func loadedPathsRow(host ChatHost, convID uint64, loaded []string) {
	root := host.WorkspacePath(convID)
	paths := make([]string, 0, len(loaded))
	for _, path := range loaded {
		if label := viewmodel.RelativePathLabel(path, root); label != "" {
			paths = append(paths, label)
		}
	}
	if len(paths) == 0 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(24), s.Padding(4, 0, 0, 0), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(host.Text().ToolLoaded()).
			Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(strings.Join(paths, ", ")).
			Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.Text), s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
	})
}

// toolImageURIs lists a tool part's returned pictures.
func toolImageURIs(part *viewmodel.Part) []string {
	var uris []string
	if part.Image != "" {
		uris = append(uris, part.Image)
	}
	for _, uri := range part.Images {
		if uri != "" {
			uris = append(uris, uri)
		}
	}
	return uris
}

// decodeToolImage decodes a data URI into a cached thumbnail bitmap.
func decodeToolImage(uri string) (toolImageBitmap, bool) {
	if entry, ok := toolImageCache[uri]; ok {
		return entry, true
	}
	if toolImageFailed[uri] {
		return toolImageBitmap{}, false
	}
	data := decodeDataURI(uri)
	if len(data) == 0 {
		toolImageFailed[uri] = true
		return toolImageBitmap{}, false
	}
	bitmap, err := ui.DecodeBitmapScaled(data, 800)
	if err != nil {
		toolImageFailed[uri] = true
		return toolImageBitmap{}, false
	}
	w, h := bitmap.Size()
	if w <= 0 || h <= 0 {
		toolImageFailed[uri] = true
		return toolImageBitmap{}, false
	}
	scale := min(1, float32(320)/float32(w), float32(200)/float32(h))
	entry := toolImageBitmap{bitmap: bitmap, width: float32(w) * scale, height: float32(h) * scale}
	toolImageCache[uri] = entry
	return entry, true
}

// decodeDataURI decodes a base64 data URI's payload.
func decodeDataURI(uri string) []byte {
	rest, ok := strings.CutPrefix(uri, "data:")
	if !ok {
		return nil
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	return data
}

// imageLabel indexes multiple pictures under one accessible name.
func imageLabel(label string, index, total int) string {
	if total <= 1 {
		return label
	}
	return fmt.Sprintf("%s %d", label, index+1)
}
