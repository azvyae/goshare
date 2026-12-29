package airdrop

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/azvyae/goshare/internal/nearby"
)

// model is what we say we are. Apple devices draw a plain icon for it.
const model = "Linux"

// offeredFile is one thing in a request to share: a file, or a folder with
// everything in it.
type offeredFile struct {
	name string
	path string // in the archive, without the leading "./"
	size int64  // 0 when unknown
	dir  bool
}

// ask is a request to share.
type ask struct {
	sender   nearby.Device
	transfer string // ties the upload to the request; older senders leave it out
	files    []offeredFile
	links    []string
}

var errMessage = errors.New("the request makes no sense")

// deviceType tells phones from tablets and computers by their model, such as
// "iPhone17,1".
func deviceType(model string) nearby.DeviceType {
	switch {
	case strings.HasPrefix(model, "iPhone"), strings.HasPrefix(model, "iPod"):
		return nearby.DevicePhone
	case strings.HasPrefix(model, "iPad"):
		return nearby.DeviceTablet
	}
	return nearby.DeviceLaptop
}

func parseAsk(body []byte) (*ask, error) {
	d, err := parseDict(body)
	if err != nil {
		return nil, err
	}
	a := &ask{sender: nearby.Device{
		Name: nearby.CleanName(text(d["SenderComputerName"])),
		Type: deviceType(text(d["SenderModelName"])),
	}}
	switch t := d["TransferID"].(type) {
	case nil:
	case string:
		a.transfer = t
	case map[string]any:
		a.transfer = text(t["id"])
	default:
		return nil, errMessage
	}
	files, _ := d["Files"].([]any)
	for _, f := range files {
		f, ok := f.(map[string]any)
		if !ok {
			return nil, errMessage
		}
		o := offeredFile{name: text(f["FileName"])}
		o.dir, _ = f["FileIsDirectory"].(bool)
		o.size, _ = f["FileSize"].(int64)
		o.path = text(f["FileBomPath"])
		if o.path == "" {
			o.path = "./" + o.name
		}
		// What gets written has to be what the question names. Photos puts each
		// of several files in a folder of its own, which we leave out.
		parts, err := splitPath(o.path)
		wrapped := len(parts) == 2 && !o.dir
		if err != nil || len(parts) != 1 && !wrapped || parts[len(parts)-1] != o.name || o.size < 0 {
			return nil, errMessage
		}
		o.path = strings.Join(parts, "/")
		if slices.ContainsFunc(a.files, func(x offeredFile) bool { return x.path == o.path }) {
			return nil, errMessage
		}
		a.files = append(a.files, o)
	}
	items, _ := d["Items"].([]any)
	for _, i := range items {
		s, ok := i.(string)
		if !ok {
			return nil, errMessage
		}
		a.links = append(a.links, nearby.CleanName(s))
	}
	if (len(a.files) == 0) == (len(a.links) == 0) {
		return nil, errMessage
	}
	return a, nil
}

func parseDict(body []byte) (map[string]any, error) {
	v, err := decodePlist(body)
	if err != nil {
		return nil, err
	}
	d, ok := v.(map[string]any)
	if !ok {
		return nil, errMessage
	}
	return d, nil
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// splitPath takes a path from the other device apart. It refuses anything but
// plain names going down: the archive decides where files are written.
func splitPath(p string) ([]string, error) {
	parts := strings.Split(strings.TrimPrefix(p, "./"), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || len(part) > 255 || !utf8.ValidString(part) || strings.ContainsFunc(part, nearby.UnsafeRune) {
			return nil, fmt.Errorf("%w: file name %q", errMessage, part)
		}
	}
	return parts, nil
}

// items is the request the way the user sees it.
func (a *ask) items() []nearby.Item {
	var out []nearby.Item
	for _, f := range a.files {
		out = append(out, nearby.Item{Kind: nearby.KindFile, Name: nearby.SafeFileName(f.name), Size: f.size})
	}
	for _, l := range a.links {
		out = append(out, linkItem(l))
	}
	return out
}

func linkItem(link string) nearby.Item {
	it := nearby.Item{Kind: nearby.KindText, Name: link, Text: link}
	if nearby.IsURL(link) {
		it.Kind = nearby.KindURL
		if u, err := url.Parse(link); err == nil && u.Host != "" {
			it.Name = u.Host
		}
	}
	return it
}

// message is our side of a request to share.
func (a *ask) message(self nearby.Device, id string) []byte {
	kind, files, items := "files", []any{}, []any{}
	if len(a.links) > 0 {
		kind = "links"
	}
	for _, f := range a.files {
		files = append(files, map[string]any{
			"FileName":                  f.name,
			"FileType":                  fileType(f.name, f.dir),
			"FileBomPath":               "./" + f.path,
			"FileIsDirectory":           f.dir,
			"FileSize":                  f.size,
			"ShouldConvertMediaFormats": false,
		})
	}
	for _, l := range a.links {
		items = append(items, l)
	}
	// An iPhone that finds no TransferID says yes without asking anyone, then
	// drops the files.
	return encodePlist(map[string]any{
		"TransferID":          map[string]any{"id": a.transfer},
		"TransferType":        map[string]any{kind: map[string]any{}},
		"SenderComputerName":  self.Name,
		"SenderModelName":     model,
		"SenderID":            id,
		"BundleID":            "com.apple.finder",
		"ConvertMediaFormats": false,
		"Files":               files,
		"Items":               items,
	})
}

// fileTypes are the type names Apple uses in place of MIME types. The phone
// goes by them to put a photo in Photos.
var fileTypes = map[string]string{
	".jpg": "public.jpeg", ".jpeg": "public.jpeg", ".png": "public.png", ".gif": "com.compuserve.gif",
	".heic": "public.heic", ".heif": "public.heif", ".tif": "public.tiff", ".tiff": "public.tiff",
	".webp": "org.webmproject.webp", ".mov": "com.apple.quicktime-movie", ".mp4": "public.mpeg-4",
	".m4a": "com.apple.m4a-audio", ".mp3": "public.mp3", ".wav": "com.microsoft.waveform-audio",
	".pdf": "com.adobe.pdf", ".txt": "public.plain-text", ".md": "net.daringfireball.markdown",
	".html": "public.html", ".htm": "public.html", ".rtf": "public.rtf", ".vcf": "public.vcard",
	".ics": "com.apple.ical.ics", ".zip": "public.zip-archive", ".json": "public.json",
	".csv": "public.comma-separated-values-text", ".doc": "com.microsoft.word.doc",
	".docx": "org.openxmlformats.wordprocessingml.document", ".xls": "com.microsoft.excel.xls",
	".xlsx": "org.openxmlformats.spreadsheetml.sheet", ".ppt": "com.microsoft.powerpoint.ppt",
	".pptx": "org.openxmlformats.presentationml.presentation",
}

func fileType(name string, dir bool) string {
	if dir {
		return "public.folder"
	}
	if t := fileTypes[strings.ToLower(filepath.Ext(name))]; t != "" {
		return t
	}
	return "public.data"
}
