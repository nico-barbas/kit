package media

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nico-barbas/kit/core"
)

var (
	PluginManifest = core.PluginManifest{
		Name:         "media",
		Version:      "0.0.1-a",
		Dependencies: []string{},
	}
)

// TODO(nico): need a way to register supported languages globally
// Either a MediaContext struct or a global variables. Context is
// better as it makes it easier to talk to different systems

type (
	// Fat struct? We can start with only images and videos and see how it grows
	Media struct {
		ID       int64    `db:"id" json:"id"`
		Key      string   `db:"key" json:"key"`
		MimeType MimeType `db:"mime_type" json:"mime_type"`
		Width    int32    `db:"width" json:"width"`
		Height   int32    `db:"height" json:"height"`
		ByteSize int64    `db:"byte_size" json:"byte_size"`
		Hash     string   `db:"hash" json:"hash"`

		// Simple slice is fine for now
		// Map would be more convenient but..
		Metadata []MediaMetadata `db:"-" json:"metadata"`
	}

	MediaMetadata struct {
		ID       int64  `db:"id" json:"id"`
		ParentID int64  `db:"parent_id" json:"parent_id"`
		Lang     string `db:"lang" json:"lang"`
		AltText  string `db:"alt_text" json:"alt_text"`
		Caption  string `db:"caption" json:"caption"`
	}

	MediaURLResolver struct {
		publicBase string
	}

	MimeType uint32
)

// We can easily support more
const (
	MimeTypeInvalid MimeType = iota
	MimeTypeBinaryOctetStream
	MimeTypeTextPlain
	MimeTypeImageJPEG
	MimeTypeImagePNG
	MimeTypeImageWEBP
	MimeTypeVideoMP4
	MimeType_MAX
)

var errInvalidMimeType = errors.New("invalid mime type")

var mimeTypeStringLookup = [MimeType_MAX]struct {
	mimeType    string
	allowedExts []string
}{
	MimeTypeInvalid:           {"invalid", []string{"invalid"}},
	MimeTypeBinaryOctetStream: {"binary/octet-stream", []string{".bin"}},
	MimeTypeTextPlain:         {"text/plain", []string{".txt"}},
	MimeTypeImageJPEG:         {"image/jpeg", []string{".jpg", ".jpeg"}},
	MimeTypeImagePNG:          {"image/png", []string{".png"}},
	MimeTypeImageWEBP:         {"image/webp", []string{".webp"}},
	MimeTypeVideoMP4:          {"video/mp4", []string{".mp4"}},
}

func (t MimeType) String() string {
	if t >= MimeType_MAX {
		t = MimeTypeInvalid
	}

	return mimeTypeStringLookup[t].mimeType
}

func (t MimeType) MarshalText() ([]byte, error) {
	if t == MimeTypeInvalid || t >= MimeType_MAX {
		return nil, errInvalidMimeType
	}

	return []byte(t.String()), nil
}

func (t *MimeType) UnmarshalText(text []byte) error {
	v := string(text)
	var out MimeType
	for kind, l := range mimeTypeStringLookup {
		if v == l.mimeType {
			out = MimeType(kind)
			break
		}
	}

	if out == MimeTypeInvalid || out >= MimeType_MAX {
		return fmt.Errorf("%w: %s", errInvalidMimeType, v)
	}

	*t = out
	return nil
}

func (t *MimeType) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return t.UnmarshalText([]byte(v))
	case []byte:
		return t.UnmarshalText(v)
	default:
		return fmt.Errorf("%w: cannot scan %T", errInvalidMimeType, src)
	}

}

func (t MimeType) Value() (driver.Value, error) {
	b, err := t.MarshalText()
	return string(b), err
}

func MimeTypeFromExt(ext string) MimeType {
	e := strings.ToLower(ext)

	for kind, l := range mimeTypeStringLookup {
		if slices.Contains(l.allowedExts, e) {
			return MimeType(kind)
		}
	}

	return MimeTypeInvalid
}

//------------------------Media url resolver------------------------//

func (r MediaURLResolver) URL(key string) string {
	return r.publicBase + key
}
