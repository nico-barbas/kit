package media

/*
Multi-backend storage implementation.
- S3
- Disk

Validation is stricter than necessary on S3 to try to keep all backend compatible
and swappable with as little migration as possible
*/

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nico-barbas/kit/core"
	"github.com/nico-barbas/kit/types"
)

// NOTE(nico): Inline all the providers for now
// Kit only support s3 and disk for now so it's fine

type Storage interface {
	PublicBaseURL() string
	Stat(ctx context.Context, key string) (ObjectStatResult, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Put(ctx context.Context, info *ObjectPutInfo) error
	Delete(ctx context.Context, key string) error
}

type (
	ObjectStatResult struct {
		ByteSize int64
		LastMod  time.Time
		MimeType MimeType
		// Probably don't need to storage tier?
		// What about the metadata?
	}

	ObjectPutInfo struct {
		Key      string
		Hash     string
		MimeType MimeType
		Data     io.Reader
		ByteSize int64
	}
)

// Maybe those should be public. Usage will tell
var (
	errInvalidObjectPutInfo = errors.New("invalid storage object put info")
	errInvalidObjectKey     = errors.New("invalid object key")
)

func ValidateObjectKey(key string) error {
	if len(key) == 0 {
		return errInvalidObjectKey
	}

	if key == "." || key == ".." {
		return errInvalidObjectKey
	}

	if !fs.ValidPath(key) {
		return errInvalidObjectKey
	}

	for _, r := range key {
		if r == utf8.RuneError || r == '\\' || unicode.Is(unicode.C, r) {
			return errInvalidObjectKey
		}
	}

	return nil
}

//--------------------S3 storage implementation---------------------//

type (
	S3Storage struct {
		url       string
		region    string
		accessKey string
		secretKey string

		client *http.Client
	}

	S3URLPattern int

	S3StorageCreateInfo struct {
		Pattern  S3URLPattern
		Bucket   string
		Endpoint string
		Region   string

		AccessKey string
		SecretKey string
	}

	s3Error struct {
		Code             string `xml:"Code"`
		Message          string `xml:"Message"`
		RequestID        string `xml:"RequestId"`
		StringToSign     string `xml:"StringToSign"`
		CanonicalRequest string `xml:"CanonicalRequest"`
	}
)

const (
	S3URLPatternInvalid S3URLPattern = iota
	S3URLPatternPath
	S3URLPatternVirtualHost
	S3URLPattern_MAX
)

const (
	emptyS3StoragePayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

var errInvalidS3StorageCreateInfo = errors.New("invalid s3 storage create info")

func NewS3Storage(info *S3StorageCreateInfo) (*S3Storage, error) {
	if info == nil {
		return nil, errInvalidS3StorageCreateInfo
	}

	if info.Pattern == S3URLPatternInvalid || info.Pattern >= S3URLPattern_MAX {
		return nil, fmt.Errorf("%w: invalid pattern", errInvalidS3StorageCreateInfo)
	}

	if len(info.Bucket) == 0 || len(info.Endpoint) == 0 || len(info.Region) == 0 {
		return nil, fmt.Errorf(
			"%w: invalid bucket %s, endpoint %s, region %s",
			errInvalidS3StorageCreateInfo, info.Bucket, info.Endpoint, info.Bucket,
		)
	}

	if len(info.AccessKey) == 0 || len(info.SecretKey) == 0 {
		return nil, fmt.Errorf("%w: invalid keys", errInvalidS3StorageCreateInfo)
	}

	storage := &S3Storage{
		// We could validate the information against a known list
		// or at least warn
		region:    info.Region,
		accessKey: info.AccessKey,
		secretKey: info.SecretKey,
	}
	switch info.Pattern {
	case S3URLPatternPath:
		storage.url = fmt.Sprintf("https://%s/%s/", info.Endpoint, info.Bucket)
	case S3URLPatternVirtualHost:
		storage.url = fmt.Sprintf("https://%s.%s/", info.Bucket, info.Endpoint)
	}

	storage.client = &http.Client{}

	return storage, nil
}

func (s *S3Storage) PublicBaseURL() string {
	return s.url
}

func (s *S3Storage) objectURL(key string) string {
	return fmt.Sprintf(
		"%s%s",
		s.url,
		strings.Join(
			types.MapSlice(strings.SplitSeq(key, "/"), core.RFC3986Encode), "/",
		),
	)
}

func (s *S3Storage) signInfo(payloadHash string) *core.SigV4SignInfo {
	return &core.SigV4SignInfo{
		PayloadHash: payloadHash,
		ReqTime:     time.Now(),
		AccessKey:   s.accessKey,
		SecretKey:   s.secretKey,
		Region:      s.region,
		Service:     "s3",
		Terminator:  "aws4_request",
	}
}

func (s *S3Storage) checkResponseStatus(r *http.Response) error {
	if r.StatusCode >= http.StatusOK && r.StatusCode < http.StatusMultipleChoices {
		return nil
	}

	genericResponseError := func() error {
		return fmt.Errorf("s3 storage resp status not OK: %d", r.StatusCode)
	}

	if r.ContentLength == 0 {
		if r.StatusCode == http.StatusNotFound {
			return ErrNotFound
		}
		return genericResponseError()
	}

	reader := io.LimitReader(r.Body, 8*1024)

	var s3err s3Error
	if err := xml.NewDecoder(reader).Decode(&s3err); err != nil {
		return genericResponseError()
	}

	if s3err.Code == "NoSuchBucket" {
		return fmt.Errorf("s3 storage: no such bucket")
	}

	return fmt.Errorf(
		"s3 storage resp status not OK: %s %s", s3err.Code, s3err.Message,
	)
}

func (s *S3Storage) newRequestWithContext(
	ctx context.Context,
	method string,
	key string,
	hash string,
	body io.Reader,
	mimeType types.Option[MimeType],
) (*http.Request, error) {
	target := s.objectURL(key)

	req, err := http.NewRequestWithContext(
		ctx, method, target, body,
	)
	if err != nil {
		return nil, fmt.Errorf("s3 storage req: %w", err)
	}

	t, some := mimeType.Get()
	if some {
		req.Header.Set("Content-Type", t.String())
	}

	sign, err := core.SigV4Sign(req, s.signInfo(hash))
	if err != nil {
		return nil, fmt.Errorf("s3 storage req sig: %w", err)
	}

	req.Header.Set("X-Amz-Date", sign.AmzDate)
	req.Header.Set("X-Amz-Content-Sha256", sign.ContentSHA256)
	req.Header.Set("Authorization", sign.Authorization)

	return req, nil
}

func (s *S3Storage) Stat(ctx context.Context, key string) (ObjectStatResult, error) {
	if err := ValidateObjectKey(key); err != nil {
		return ObjectStatResult{}, fmt.Errorf("s3 storage key: %w", err)
	}

	req, err := s.newRequestWithContext(
		ctx,
		http.MethodHead,
		key,
		emptyS3StoragePayloadSHA256,
		nil,
		types.None[MimeType](),
	)
	if err != nil {
		return ObjectStatResult{}, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return ObjectStatResult{}, fmt.Errorf("s3 storage resp: %w", err)
	}
	defer resp.Body.Close()

	if err := s.checkResponseStatus(resp); err != nil {
		return ObjectStatResult{}, err
	}

	result := ObjectStatResult{
		ByteSize: resp.ContentLength,
	}

	lastMod, err := time.Parse(time.RFC1123, resp.Header.Get("Last-Modified"))
	if err != nil {
		return ObjectStatResult{}, fmt.Errorf("s3 storage stat last modified: %w", err)
	}
	result.LastMod = lastMod

	if err := result.MimeType.UnmarshalText([]byte(resp.Header.Get("Content-Type"))); err != nil {
		return ObjectStatResult{}, fmt.Errorf("s3 storage stat mime type: %w", err)
	}

	return result, nil
}

func (s *S3Storage) Open(
	ctx context.Context, key string,
) (io.ReadCloser, error) {
	if err := ValidateObjectKey(key); err != nil {
		return nil, fmt.Errorf("s3 storage key: %w", err)
	}

	req, err := s.newRequestWithContext(
		ctx,
		http.MethodGet,
		key,
		emptyS3StoragePayloadSHA256,
		nil,
		types.None[MimeType](),
	)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("s3 storage resp: %w", err)
	}

	if err := s.checkResponseStatus(resp); err != nil {
		resp.Body.Close()
		return nil, err
	}

	return resp.Body, nil
}

func (s *S3Storage) Put(
	ctx context.Context, info *ObjectPutInfo,
) error {
	if info == nil {
		return fmt.Errorf("s3 storage: %w", errInvalidObjectPutInfo)
	}

	if err := ValidateObjectKey(info.Key); err != nil {
		return fmt.Errorf("s3 storage key: %w", err)
	}

	if info.MimeType == MimeTypeInvalid || info.MimeType >= MimeType_MAX {
		return fmt.Errorf("s3 storage: invalid mime type")
	}

	req, err := s.newRequestWithContext(
		ctx,
		http.MethodPut,
		info.Key,
		info.Hash,
		info.Data,
		types.Some(info.MimeType),
	)
	if err != nil {
		return err
	}
	req.ContentLength = info.ByteSize

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 storage resp: %w", err)
	}
	defer resp.Body.Close()

	if err := s.checkResponseStatus(resp); err != nil {
		return err
	}

	return nil
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	if err := ValidateObjectKey(key); err != nil {
		return fmt.Errorf("s3 storage key: %w", err)
	}

	req, err := s.newRequestWithContext(
		ctx,
		http.MethodDelete,
		key,
		emptyS3StoragePayloadSHA256,
		nil,
		types.None[MimeType](),
	)
	if err != nil {
		return err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 storage resp: %w", err)
	}
	defer resp.Body.Close()

	if err := s.checkResponseStatus(resp); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}

	return nil
}

//-------------------Disk storage implementation--------------------//

type DiskStorage struct {
	root          *os.Root
	publicBaseURL string
}

func NewDiskStorage(path string, publicBaseURL string) (*DiskStorage, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, fmt.Errorf("disk storage create: %w", err)
	}

	return &DiskStorage{
		root:          root,
		publicBaseURL: publicBaseURL,
	}, nil
}

func (d *DiskStorage) PublicBaseURL() string {
	return d.publicBaseURL
}

func (d *DiskStorage) Stat(ctx context.Context, key string) (ObjectStatResult, error) {
	if err := ValidateObjectKey(key); err != nil {
		return ObjectStatResult{}, fmt.Errorf("disk storage key: %w", err)
	}

	stat, err := d.root.Stat(key)

	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		return ObjectStatResult{}, ErrNotFound
	default:
		return ObjectStatResult{}, fmt.Errorf("disk storage stat: %w", err)
	}

	if stat.IsDir() {
		return ObjectStatResult{}, ErrNotFound
	}

	mimeType := MimeTypeFromExt(path.Ext(key))
	if mimeType == MimeTypeInvalid || mimeType >= MimeType_MAX {
		return ObjectStatResult{}, fmt.Errorf("disk storage stat: invalid mime type")
	}

	return ObjectStatResult{
		ByteSize: stat.Size(),
		LastMod:  stat.ModTime(),
		MimeType: mimeType,
	}, nil
}

func (d *DiskStorage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ValidateObjectKey(key); err != nil {
		return nil, fmt.Errorf("disk storage key: %w", err)
	}

	file, err := d.root.Open(key)

	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("disk storage open: %w", err)
	}

	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("disk storage open: %w", err)
	}

	if stat.IsDir() {
		file.Close()
		return nil, ErrNotFound
	}

	return file, nil
}

func (d *DiskStorage) Put(ctx context.Context, info *ObjectPutInfo) error {
	if info == nil {
		return fmt.Errorf("disk storage: %w", errInvalidObjectPutInfo)
	}

	if err := ValidateObjectKey(info.Key); err != nil {
		return fmt.Errorf("disk storage key: %w", err)
	}

	if info.MimeType == MimeTypeInvalid || info.MimeType >= MimeType_MAX {
		return fmt.Errorf("disk storage: invalid mime type")
	}

	dir := path.Dir(info.Key)
	base := path.Base(info.Key)
	ext := path.Ext(info.Key)

	extMimeType := MimeTypeFromExt(ext)
	if extMimeType != info.MimeType {
		return fmt.Errorf(
			"disk storage conflicting mime type and extension: expected %v, got %v",
			extMimeType,
			info.MimeType,
		)
	}

	if err := d.root.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("disk storage create path: %w", err)
	}

	buf := [16]byte{}
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Errorf("disk storage create temp name: %w", err)
	}

	tmpPath := fmt.Sprintf(
		"%s/%s.%s.temp",
		dir,
		hex.EncodeToString(buf[:]),
		base,
	)

	tmp, err := d.root.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("disk storage create temp: %w", err)
	}

	h := sha256.New()
	writer := io.MultiWriter(tmp, h)

	size, err := io.Copy(writer, info.Data)
	if err != nil {
		tmp.Close()
		d.root.Remove(tmpPath)
		return fmt.Errorf("disk storage write temp: %w", err)
	}

	if size != info.ByteSize {
		tmp.Close()
		d.root.Remove(tmpPath)
		return fmt.Errorf("disk storage write temp: actual size and declared size differ")
	}

	if hex.EncodeToString(h.Sum(nil)) != info.Hash {
		tmp.Close()
		d.root.Remove(tmpPath)
		return fmt.Errorf("disk storage write: actual hash and declared hash differ")
	}

	if err := tmp.Close(); err != nil {
		d.root.Remove(tmpPath)
		return fmt.Errorf("disk storage close temp: %w", err)
	}

	if err := d.root.Rename(tmpPath, info.Key); err != nil {
		d.root.Remove(tmpPath)
		return fmt.Errorf("disk storage atomic file rename: %w", err)
	}

	return nil
}

func (d *DiskStorage) Delete(ctx context.Context, key string) error {
	if err := ValidateObjectKey(key); err != nil {
		return fmt.Errorf("disk storage key: %w", err)
	}

	if err := d.root.Remove(key); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("disk storage delete: %w", err)
	}

	return nil
}
