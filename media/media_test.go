package media_test

import (
	"testing"

	"github.com/nico-barbas/kit/media"
)

func TestMimeType(t *testing.T) {
	tests := []struct {
		mimeType       media.MimeType
		mimeTypeString string
		extCases       []string
		valid          bool
	}{
		{
			mimeType: media.MimeTypeInvalid,
			valid:    false,
		},
		{
			mimeType:       media.MimeTypeBinaryOctetStream,
			mimeTypeString: "binary/octet-stream",
			extCases:       []string{".bin", ".BIN"},
			valid:          true,
		},
		{
			mimeType:       media.MimeTypeTextPlain,
			mimeTypeString: "text/plain",
			extCases:       []string{".txt", ".TXT"},
			valid:          true,
		},
		{
			mimeType:       media.MimeTypeImageJPEG,
			mimeTypeString: "image/jpeg",
			extCases:       []string{".jpg", ".jpeg", ".JPG", ".JPEG"},
			valid:          true,
		},
		{
			mimeType:       media.MimeTypeImagePNG,
			mimeTypeString: "image/png",
			extCases:       []string{".png", ".PNG"},
			valid:          true,
		},
		{
			mimeType:       media.MimeTypeImageWEBP,
			mimeTypeString: "image/webp",
			extCases:       []string{".webp", ".WEBP"},
			valid:          true,
		},
		{
			mimeType:       media.MimeTypeVideoMP4,
			mimeTypeString: "video/mp4",
			extCases:       []string{".mp4", ".MP4"},
			valid:          true,
		},
		{
			mimeType: media.MimeType_MAX,
			valid:    false,
		},
	}

	for _, test := range tests {
		b, err := test.mimeType.MarshalText()
		if err != nil && test.valid {
			t.Errorf("[%s] failed marshal while valid: %q", test.mimeTypeString, err)
		}

		if !test.valid {
			continue
		}

		var mt media.MimeType
		if err := mt.UnmarshalText(b); err != nil {
			t.Errorf("[%s] failed unmarsahl: %q", test.mimeTypeString, err)
		}

		if test.mimeType != mt {
			t.Errorf("[%s] failed marshal-unmarsahl round trip", test.mimeTypeString)
		}

		for _, ext := range test.extCases {
			if mt := media.MimeTypeFromExt(ext); mt != test.mimeType {
				t.Errorf(
					"[%s] failed decode from file extension: expected %v, got %v",
					test.mimeTypeString,
					test.mimeType,
					mt,
				)
			}
		}
	}
}
