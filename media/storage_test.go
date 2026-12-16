package media_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"testing"

	"github.com/nico-barbas/kit/media"
)

func TestValidateObjectKey(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		valid bool
	}{
		{
			name:  "valid path",
			key:   "ab/cd/x.webp",
			valid: true,
		},
		{
			name:  "valid key with ext",
			key:   "x.png",
			valid: true,
		},
		{
			name:  "invalid empty key",
			key:   "",
			valid: false,
		},
		{
			name:  "invalid key start",
			key:   "/a",
			valid: false,
		},
		{
			name:  "invalid special case",
			key:   ".",
			valid: false,
		},
		{
			name:  "invalid key end",
			key:   "a/",
			valid: false,
		},
		{
			name:  "invalid empty path sequence",
			key:   "a//b",
			valid: false,
		},
		{
			name:  "invalid relative path",
			key:   "../a",
			valid: false,
		},
		{
			name:  "invalid dot path sequence",
			key:   "a/./b",
			valid: false,
		},
		{
			name:  "invalid escaped character",
			key:   "a\b",
			valid: false,
		},
		{
			name:  "invalid NUL character",
			key:   "c\u0000b/a.png",
			valid: false,
		},
		{
			name:  "invalid utf-8 character",
			key:   "a\xffb",
			valid: false,
		},
	}

	for _, test := range tests {
		err := media.ValidateObjectKey(test.key)
		switch {
		case err == nil && !test.valid:
			t.Errorf("[%s] validated key when mark as invalid", test.name)
		case err != nil && test.valid:
			t.Errorf("[%s] failed validation when marked as valid: %q", test.name, err)
		}
	}
}

func TestDiskStorage(t *testing.T) {
	testStorageConformance(t, func(t *testing.T) media.Storage {
		s, err := media.NewDiskStorage(t.TempDir(), "/media/")
		if err != nil {
			t.Fatal(err)
		}

		return s
	})
}

func TestS3Storage(t *testing.T) {
	if os.Getenv("S3_STORAGE_ACCESS_KEY") == "" {
		t.Skip("S3 env vars not set")
	}

	testStorageConformance(t, func(t *testing.T) media.Storage {
		// FIXME(nico): need to check for all the env vars to not
		// crash the test
		s3AccessKey := os.Getenv("S3_STORAGE_ACCESS_KEY")
		s3SecretKey := os.Getenv("S3_STORAGE_SECRET_KEY")
		s3Endpoint := os.Getenv("S3_STORAGE_ENDPOINT")
		s3Region := os.Getenv("S3_STORAGE_REGION")
		s3StorageName := os.Getenv("S3_STORAGE_NAME")

		s, err := media.NewS3Storage(&media.S3StorageCreateInfo{
			Pattern:   media.S3URLPatternVirtualHost,
			Bucket:    s3StorageName,
			Endpoint:  s3Endpoint,
			Region:    s3Region,
			AccessKey: s3AccessKey,
			SecretKey: s3SecretKey,
		})
		if err != nil {
			t.Fatal(err)
		}

		return s
	})
}

func testStorageConformance(t *testing.T, newStorage func(*testing.T) media.Storage) {
	scenarios := []struct {
		name string
		run  func(t *testing.T, s media.Storage)
	}{
		{"put then read", testStoragePutOpen},
		{"missing key", testStorageMissingKey},
		{"delete is idempotent", testStorageIdempotentDelete},
		{"put overwrites", testStoragePutOverwrite},
		{"put rejects bad input", testStoragePutBadInput},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			scenario.run(t, newStorage(t))
		})
	}
}

func newObjectPutInfo(key string, mimeType media.MimeType, data []byte) *media.ObjectPutInfo {
	sum := sha256.Sum256(data)
	return &media.ObjectPutInfo{
		Key:      key,
		Hash:     hex.EncodeToString(sum[:]),
		MimeType: mimeType,
		Data:     bytes.NewReader(data),
		ByteSize: int64(len(data)),
	}
}

func testStoragePutOpen(t *testing.T, s media.Storage) {
	info := newObjectPutInfo("hello.txt", media.MimeTypeTextPlain, []byte("hello world"))

	if err := s.Put(context.Background(), info); err != nil {
		t.Error(err)
	}

	reader, err := s.Open(context.Background(), info.Key)
	if err != nil {
		t.Error(err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if info.ByteSize != int64(len(data)) {
		t.Errorf("read back: expected %d, got %d", info.ByteSize, len(data))
	}
}

func testStorageMissingKey(t *testing.T, s media.Storage)       {}
func testStorageIdempotentDelete(t *testing.T, s media.Storage) {}
func testStoragePutOverwrite(t *testing.T, s media.Storage)     {}
func testStoragePutBadInput(t *testing.T, s media.Storage)      {}
