package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nico-barbas/kit/types"
)

type SigV4SignInfo struct {
	PayloadHash string
	ReqTime     time.Time
	AccessKey   string
	SecretKey   string
	Region      string
	Service     string
	Terminator  string
}

type SigV4SignResult struct {
	AmzDate       string
	ContentSHA256 string
	Authorization string
}

var (
	errNullSigV4HTTPHeader  = errors.New("null sigv4 http header")
	errInvalidSigV4SignInfo = errors.New("invalid sigv4 create info")
)

var sigv4SignedHeaders = map[string]struct{}{
	"content-type":        {},
	"content-md5":         {},
	"cache-control":       {},
	"content-disposition": {},
	"content-encoding":    {},
	"range":               {},
	"date":                {},
}

func SigV4Sign(req *http.Request, info *SigV4SignInfo) (SigV4SignResult, error) {
	type queryValue struct {
		key    string
		values []string
	}

	if req == nil {
		return SigV4SignResult{}, errNullSigV4HTTPHeader
	}

	if info == nil || len(info.PayloadHash) == 0 {
		return SigV4SignResult{}, errInvalidSigV4SignInfo
	}

	amzDate := info.ReqTime.UTC().Format("20060102T150405Z")
	yyyymmddDate := info.ReqTime.UTC().Format("20060102")
	builder := strings.Builder{}

	// Method + uri
	fmt.Fprintf(
		&builder,
		"%s\n%s\n",
		req.Method,
		strings.Join(
			types.MapSlice(strings.SplitSeq(req.URL.Path, "/"), RFC3986Encode), "/",
		),
	)

	values := req.URL.Query()
	sortedValues := make([]queryValue, 0, len(values))
	for key, values := range values {
		sortedValues = append(sortedValues, queryValue{
			key:    key,
			values: values,
		})
	}

	slices.SortFunc(sortedValues, func(a, b queryValue) int {
		return strings.Compare(a.key, b.key)
	})

	// Query strings
	for i, q := range sortedValues {
		key := RFC3986Encode(q.key)
		slices.Sort(q.values)

		for j, v := range q.values {
			fmt.Fprintf(
				&builder,
				"%s=%s",
				key,
				RFC3986Encode(v),
			)
			if j < len(q.values)-1 {
				builder.WriteRune('&')
			}
		}
		if i < len(sortedValues)-1 {
			builder.WriteRune('&')
		}
	}
	builder.WriteRune('\n')

	joinTrimmed := func(values []string) string {
		trimmed := make([]string, 0, len(values))
		for _, v := range values {
			trimmed = append(trimmed, strings.Join(strings.Fields(v), " "))
		}

		return strings.Join(trimmed, ",")
	}

	shouldSign := func(h string) bool {
		if strings.HasPrefix(h, "x-amz-") {
			return true
		}

		_, exist := sigv4SignedHeaders[h]
		return exist
	}

	headerNames := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	headerValues := map[string]string{
		"x-amz-content-sha256": info.PayloadHash,
		"x-amz-date":           amzDate,
	}
	if len(req.Host) != 0 {
		headerValues["host"] = req.Host
	} else {
		headerValues["host"] = req.URL.Host
	}

	for k, values := range req.Header {
		headerName := strings.ToLower(k)
		switch headerName {
		case "host", "x-amz-date", "x-amz-content-sha256":
			continue
		default:
			if !shouldSign(headerName) {
				continue
			}
		}

		headerValues[headerName] = joinTrimmed(values)
		headerNames = append(headerNames, headerName)
	}
	slices.Sort(headerNames)

	// Canonical headers
	for _, headerName := range headerNames {
		fmt.Fprintf(
			&builder, "%s:%s\n", headerName, headerValues[headerName],
		)
	}

	signedHeaders := strings.Join(headerNames, ";")

	// Payload hash
	fmt.Fprintf(
		&builder,
		"\n%s\n%s",
		signedHeaders,
		info.PayloadHash,
	)

	reqHash := SigV4Hash([]byte(builder.String()))

	// Credential scope
	credScope := fmt.Sprintf(
		"%s/%s/%s/%s",
		yyyymmddDate,
		info.Region,
		info.Service,
		info.Terminator,
	)

	stringToSign := fmt.Sprintf(
		"%s\n%s\n%s\n%s",
		// Algorithm
		"AWS4-HMAC-SHA256",
		// timeStampISO8601Format
		amzDate,
		// Credential scope
		credScope,
		// Request hash
		reqHash,
	)

	dateKey := sigv4HMACSHA256([]byte("AWS4"+info.SecretKey), []byte(yyyymmddDate))
	dateRegionKey := sigv4HMACSHA256([]byte(dateKey), []byte(info.Region))
	dateRegionServiceKey := sigv4HMACSHA256([]byte(dateRegionKey), []byte(info.Service))
	signingKey := sigv4HMACSHA256([]byte(dateRegionServiceKey), []byte(info.Terminator))

	signature := sigv4HMACSHA256([]byte(signingKey), []byte(stringToSign))

	return SigV4SignResult{
		AmzDate:       amzDate,
		ContentSHA256: info.PayloadHash,
		Authorization: fmt.Sprintf(
			"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
			info.AccessKey,
			credScope,
			signedHeaders,
			hex.EncodeToString(signature),
		),
	}, nil
}

func SigV4Hash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// NOTE(nico): very shitty implementation
func RFC3986Encode(input string) string {
	return strings.ReplaceAll(url.QueryEscape(input), "+", "%20")
}

func sigv4HMACSHA256(key, payload []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return mac.Sum(nil)
}
