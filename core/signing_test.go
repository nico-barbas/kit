package core_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nico-barbas/kit/core"
)

const (
	awsExampleHost       = "examplebucket.s3.amazonaws.com"
	awsExampleAmzDate    = "20130524T000000Z"
	awsExampleCredential = "AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request"

	emptyPayloadSHA256   = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	welcomePayloadBody   = "Welcome to Amazon S3."
	welcomePayloadSHA256 = "44ce7dd67c959e0d3524ffac1771dfbba87d2b6b4b4e99e42034a8b803f8b072"
)

func awsExampleSigV4SignInfo(payloadHash string) *core.SigV4SignInfo {
	return &core.SigV4SignInfo{
		PayloadHash: payloadHash,
		ReqTime:     time.Date(2013, time.May, 24, 0, 0, 0, 0, time.UTC),
		AccessKey:   "AKIAIOSFODNN7EXAMPLE",
		SecretKey:   "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		Region:      "us-east-1",
		Service:     "s3",
		Terminator:  "aws4_request",
	}
}

func TestSigV4SignGolden(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		headers     map[string]string
		body        string
		payloadHash string

		wantSignedHeaders string
		wantSignature     string
	}{
		{
			// Canonical request hash: 7344ae5b7ee6c3e7e6b0fe0640412a37625d1fbfff95c48bbb2dc43964946972
			name:              "GET Object",
			method:            http.MethodGet,
			target:            "/test.txt",
			headers:           map[string]string{"Range": "bytes=0-9"},
			payloadHash:       emptyPayloadSHA256,
			wantSignedHeaders: "host;range;x-amz-content-sha256;x-amz-date",
			wantSignature:     "f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41",
		},
		{
			// "$" percent-encoded as %24 in the canonical URI.
			// Canonical request hash: 9e0e90d9c76de8fa5b200d8c849cd5b8dc7a3be3951ddb7f6a76b4158342019d
			name:   "PUT Object",
			method: http.MethodPut,
			target: "/test$file.text",
			headers: map[string]string{
				"Date":                "Fri, 24 May 2013 00:00:00 GMT",
				"X-Amz-Storage-Class": "REDUCED_REDUNDANCY",
			},
			body:              welcomePayloadBody,
			payloadHash:       welcomePayloadSHA256,
			wantSignedHeaders: "date;host;x-amz-content-sha256;x-amz-date;x-amz-storage-class",
			wantSignature:     "98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd",
		},
		{
			// A valueless query parameter canonicalizes to "lifecycle=".
			// Canonical request hash: 9766c798316ff2757b517bc739a67f6213b4ab36dd5da2f94eaebf79c77395ca
			name:              "GET Bucket Lifecycle",
			method:            http.MethodGet,
			target:            "/?lifecycle",
			payloadHash:       emptyPayloadSHA256,
			wantSignedHeaders: "host;x-amz-content-sha256;x-amz-date",
			wantSignature:     "fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543",
		},
		{
			// Canonical request hash: df57d21db20da04d7fa30298dd4488ba3a2b47ca3a489c74750e0f1e7df1b9b7
			name:              "List Objects",
			method:            http.MethodGet,
			target:            "/?max-keys=2&prefix=J",
			payloadHash:       emptyPayloadSHA256,
			wantSignedHeaders: "host;x-amz-content-sha256;x-amz-date",
			wantSignature:     "34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req, err := http.NewRequest(
				test.method,
				fmt.Sprintf("https://%s%s", awsExampleHost, test.target),
				strings.NewReader(test.body),
			)
			if err != nil {
				t.Fatalf("[%s] HTTP %s failed request error=%v", test.name, test.method, err)
			}

			req.Header.Set("X-Amz-Date", awsExampleAmzDate)
			req.Header.Set("X-Amz-Content-Sha256", test.payloadHash)
			for k, v := range test.headers {
				req.Header.Set(k, v)
			}

			got, err := core.SigV4Sign(req, awsExampleSigV4SignInfo(test.payloadHash))
			if err != nil {
				t.Fatalf("[%s] SigV4Sign() error=%v", test.name, err)
			}

			if got.AmzDate != awsExampleAmzDate {
				t.Errorf("[%s] AmzDate: got %q, want %q", test.name, got.AmzDate, awsExampleAmzDate)
			}
			if got.ContentSHA256 != test.payloadHash {
				t.Errorf(
					"[%s] ContentSHA256: got %q, want %q", test.name, got.ContentSHA256, test.payloadHash,
				)
			}

			wantAuth := fmt.Sprintf(
				"AWS4-HMAC-SHA256 Credential=%s, SignedHeaders=%s, Signature=%s",
				awsExampleCredential,
				test.wantSignedHeaders,
				test.wantSignature,
			)
			if got.Authorization != wantAuth {
				t.Errorf(
					"[%s] Authorization mismatch:\ngot %s\nwant %s",
					test.name, got.Authorization, wantAuth,
				)
			}
		})
	}
}
