package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func testClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	client, err := New(Options{
		Endpoint:        endpoint,
		Region:          "us-east-1",
		PathStyle:       true,
		AccessKeyID:     "test-key",
		SecretAccessKey: "test-secret",
		HTTPClient:      &http.Client{Timeout: 2 * time.Second},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func TestListParsesPageAndUsesPathStyle(t *testing.T) {
	var gotPath string
	var gotQuery url.Values
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>datasets</Name>
  <Prefix>demo/2024/</Prefix>
  <KeyCount>1</KeyCount>
  <MaxKeys>200</MaxKeys>
  <IsTruncated>true</IsTruncated>
  <Contents>
    <Key>demo/2024/a.csv</Key>
    <LastModified>2026-11-01T00:00:00.000Z</LastModified>
    <ETag>&quot;abc123&quot;</ETag>
    <Size>42</Size>
    <StorageClass>STANDARD</StorageClass>
  </Contents>
  <CommonPrefixes><Prefix>demo/2024/sub/</Prefix></CommonPrefixes>
  <NextContinuationToken>tok-2</NextContinuationToken>
</ListBucketResult>`)
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	page, err := client.List(context.Background(), "datasets", "demo/2024/", "/", "tok-1", 200)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if gotPath != "/datasets" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotQuery.Get("list-type") != "2" || gotQuery.Get("prefix") != "demo/2024/" ||
		gotQuery.Get("delimiter") != "/" || gotQuery.Get("max-keys") != "200" ||
		gotQuery.Get("continuation-token") != "tok-1" {
		t.Fatalf("query = %v", gotQuery)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=test-key/") {
		t.Fatalf("request was not signed: %q", gotAuth)
	}

	if !page.Truncated || page.NextToken != "tok-2" {
		t.Fatalf("page = %#v", page)
	}
	if len(page.Prefixes) != 1 || page.Prefixes[0] != "demo/2024/sub/" {
		t.Fatalf("prefixes = %#v", page.Prefixes)
	}
	if len(page.Objects) != 1 {
		t.Fatalf("objects = %#v", page.Objects)
	}
	object := page.Objects[0]
	if object.Key != "demo/2024/a.csv" || object.Size != 42 || object.ETag != "abc123" {
		t.Fatalf("object = %#v", object)
	}
	if !object.LastModified.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("last modified = %s", object.LastModified)
	}
}

func TestListClassifiesErrors(t *testing.T) {
	cases := []struct {
		status int
		code   string
		want   string
	}{
		{http.StatusForbidden, "AccessDenied", ReasonAuth},
		{http.StatusNotFound, "NoSuchBucket", ReasonNotFound},
		{http.StatusInternalServerError, "InternalError", ReasonUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>nope</Message></Error>", tc.code)
			}))
			defer server.Close()

			client := testClient(t, server.URL)
			_, err := client.List(context.Background(), "datasets", "demo/", "/", "", 200)
			var s3Err *Error
			if !errors.As(err, &s3Err) || s3Err.Reason != tc.want {
				t.Fatalf("err = %#v", err)
			}
			if s3Err.Error() == "" || strings.Contains(s3Err.Error(), "nope") {
				t.Fatalf("error leaks the response body: %q", s3Err.Error())
			}
		})
	}
}

func TestHeadNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, "<Error><Code>NoSuchKey</Code></Error>")
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	_, err := client.Head(context.Background(), "datasets", "demo/2024/missing.csv")
	var s3Err *Error
	if !errors.As(err, &s3Err) || s3Err.Reason != ReasonNotFound {
		t.Fatalf("err = %#v", err)
	}
}

func TestPresignGet(t *testing.T) {
	client := testClient(t, "http://127.0.0.1:9000")
	raw, err := client.PresignGet(context.Background(), "datasets", "demo/2024/a.csv", 10*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Path != "/datasets/demo/2024/a.csv" {
		t.Fatalf("path = %q", parsed.Path)
	}
	query := parsed.Query()
	for key, want := range map[string]string{
		"X-Amz-Algorithm": "AWS4-HMAC-SHA256",
		"X-Amz-Expires":   "600",
	} {
		if got := query.Get(key); got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
	if signature := query.Get("X-Amz-Signature"); len(signature) != 64 {
		t.Fatalf("signature = %q", signature)
	}
}

func TestPresignGetPathStyleCustomEndpoint(t *testing.T) {
	// UCloud US3 / UFile style: custom endpoint, region code from the host,
	// path-style addressing.
	client, err := New(Options{
		Endpoint:        "https://s3-cn-sh2.example.com",
		Region:          "cn-sh2",
		PathStyle:       true,
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	raw, err := client.PresignGet(context.Background(), "my-bucket", "pubchem/a.csv", 10*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Host != "s3-cn-sh2.example.com" || parsed.Path != "/my-bucket/pubchem/a.csv" {
		t.Fatalf("url = %s", raw)
	}
	credential := parsed.Query().Get("X-Amz-Credential")
	if !strings.Contains(credential, "/cn-sh2/s3/aws4_request") {
		t.Fatalf("credential = %q", credential)
	}
}

func TestTimeoutIsClassified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.List(ctx, "datasets", "demo/", "/", "", 200)
	var s3Err *Error
	if !errors.As(err, &s3Err) || s3Err.Reason != ReasonTimeout || !s3Err.Retryable {
		t.Fatalf("err = %#v", err)
	}
}

func TestNewValidatesOptions(t *testing.T) {
	cases := []Options{
		{Endpoint: "ftp://example.com"},
		{Endpoint: "http://example.com", AccessKeyID: "only-key"},
		{Endpoint: "http://example.com", SecretAccessKey: "only-secret"},
	}
	for _, opts := range cases {
		if _, err := New(opts); err == nil {
			t.Fatalf("New(%#v) should fail", opts)
		}
	}
}

func TestNewAllowsDefaultAWSEndpoint(t *testing.T) {
	// An empty endpoint means the standard AWS S3 endpoint for the region.
	client, err := New(Options{
		Region:          "ap-east-1",
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	raw, err := client.PresignGet(context.Background(), "my-bucket", "prefix/file.csv", time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Virtual-hosted addressing is the default for real AWS.
	if parsed.Host != "my-bucket.s3.ap-east-1.amazonaws.com" {
		t.Fatalf("host = %q", parsed.Host)
	}
	if parsed.Path != "/prefix/file.csv" {
		t.Fatalf("path = %q", parsed.Path)
	}
}

func TestGetRangeSendsRangeHeaderAndReportsTotal(t *testing.T) {
	var gotRange string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.Header.Get("Range")
		w.Header().Set("Content-Range", "bytes 10-13/100")
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("ETag", `"etag-1"`)
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("abcd"))
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	object, err := client.GetRange(context.Background(), "datasets", "demo/a.txt", 10, 4)
	if err != nil {
		t.Fatalf("GetRange: %v", err)
	}
	defer func() { _ = object.Body.Close() }()

	if gotRange != "bytes=10-13" {
		t.Fatalf("range header = %q", gotRange)
	}
	if object.TotalSize != 100 {
		t.Fatalf("total size = %d", object.TotalSize)
	}
	if object.ContentType != "text/plain" || object.ETag != "etag-1" {
		t.Fatalf("metadata = %q/%q", object.ContentType, object.ETag)
	}
}

func TestGetRangeRejectsNonPositiveLength(t *testing.T) {
	client := testClient(t, "https://s3.example.com")
	if _, err := client.GetRange(context.Background(), "b", "k", 0, 0); err == nil {
		t.Fatal("expected an error for a zero length")
	}
}

func TestPresignGetUsesPublicEndpoint(t *testing.T) {
	client, err := New(Options{
		Endpoint:        "http://10.66.2.1:30880",
		PublicEndpoint:  "https://s3-cn-sh2.example.com",
		Region:          "cn-sh2",
		PathStyle:       true,
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	raw, err := client.PresignGet(context.Background(), "models", "qwen/config.json", 10*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Host != "s3-cn-sh2.example.com" || parsed.Path != "/models/qwen/config.json" {
		t.Fatalf("signed URL = %s", raw)
	}
}

func TestNewRejectsInvalidPublicEndpoint(t *testing.T) {
	_, err := New(Options{
		Endpoint:       "http://10.66.2.1:30880",
		PublicEndpoint: "ftp://s3.example.com",
	})
	if err == nil {
		t.Fatal("expected an error for a non-http public endpoint")
	}
}

func TestUploadMultipartAssemblesPartsInOrder(t *testing.T) {
	partSize := MaxUploadPartSize
	data := make([]byte, partSize*2+1234)
	for i := range data {
		data[i] = byte(i % 251)
	}

	var (
		uploadsCreated int
		uploadsAborted int
		completed      bool
		parts          = map[string][]byte{}
		partsMu        sync.Mutex
		uploadID       = "upload-1"
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && query.Has("uploads"):
			uploadsCreated++
			w.Header().Set("Content-Type", "application/xml")
			_, _ = fmt.Fprintf(w, `<InitiateMultipartUploadResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Bucket>medrouter</Bucket><Key>%s</Key><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, strings.TrimPrefix(r.URL.Path, "/medrouter/"), uploadID)
		case r.Method == http.MethodPut && query.Get("uploadId") == uploadID:
			body, _ := io.ReadAll(r.Body)
			partsMu.Lock()
			parts[query.Get("partNumber")] = body
			partsMu.Unlock()
			w.Header().Set("ETag", fmt.Sprintf(`"etag-%s"`, query.Get("partNumber")))
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && query.Get("uploadId") == uploadID:
			body, _ := io.ReadAll(r.Body)
			completed = strings.Contains(string(body), "<PartNumber>1</PartNumber>") &&
				strings.Contains(string(body), "<PartNumber>2</PartNumber>") &&
				strings.Contains(string(body), "<PartNumber>3</PartNumber>")
			w.Header().Set("Content-Type", "application/xml")
			_, _ = fmt.Fprint(w, `<CompleteMultipartUploadResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Bucket>medrouter</Bucket><Key>models/qwen/config.json</Key><ETag>"final-etag"</ETag></CompleteMultipartUploadResult>`)
		case r.Method == http.MethodDelete && query.Get("uploadId") == uploadID:
			uploadsAborted++
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	result, err := client.Upload(context.Background(), strings.NewReader(string(data)), UploadOptions{
		Bucket:      "medrouter",
		Key:         "models/qwen/config.json",
		ContentType: "application/json",
		Size:        int64(len(data)),
		PartSize:    64 << 20, // clamped to 8 MiB
		Concurrency: 32,       // clamped to 8
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if uploadsCreated != 1 || uploadsAborted != 0 || !completed {
		t.Fatalf("created=%d aborted=%d completed=%v", uploadsCreated, uploadsAborted, completed)
	}
	if result.Size != int64(len(data)) || result.Parts != 3 || result.ETag != "final-etag" {
		t.Fatalf("result = %#v", result)
	}
	var rebuilt []byte
	for _, n := range []string{"1", "2", "3"} {
		rebuilt = append(rebuilt, parts[n]...)
	}
	if len(parts) != 3 || len(parts["1"]) != partSize || len(parts["2"]) != partSize || len(parts["3"]) != 1234 {
		t.Fatalf("part sizes = %d/%d/%d", len(parts["1"]), len(parts["2"]), len(parts["3"]))
	}
	if string(rebuilt) != string(data) {
		t.Fatal("reassembled object does not match input")
	}
}

func TestUploadEmptyObjectUsesPut(t *testing.T) {
	var (
		putCount int
		gotKey   string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Query().Has("partNumber") {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		putCount++
		gotKey = strings.TrimPrefix(r.URL.Path, "/medrouter/")
		w.Header().Set("ETag", `"empty-etag"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	result, err := client.Upload(context.Background(), strings.NewReader(""), UploadOptions{
		Bucket: "medrouter",
		Key:    "models/empty.txt",
		Size:   0,
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if putCount != 1 || gotKey != "models/empty.txt" || result.Size != 0 || result.ETag != "empty-etag" {
		t.Fatalf("put=%d key=%q result=%#v", putCount, gotKey, result)
	}
}

func TestUploadAbortsMultipartOnPartFailure(t *testing.T) {
	var aborted bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && query.Has("uploads"):
			w.Header().Set("Content-Type", "application/xml")
			_, _ = fmt.Fprint(w, `<InitiateMultipartUploadResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Bucket>medrouter</Bucket><Key>k</Key><UploadId>u2</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprint(w, `<Error><Code>InternalError</Code></Error>`)
		case r.Method == http.MethodDelete:
			aborted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	_, err := client.Upload(context.Background(), strings.NewReader(strings.Repeat("x", MinUploadPartSize)), UploadOptions{
		Bucket: "medrouter", Key: "k", Size: MinUploadPartSize, PartSize: MinUploadPartSize, Concurrency: 1,
	})
	var s3Err *Error
	if !errors.As(err, &s3Err) || s3Err.Reason != ReasonUnavailable {
		t.Fatalf("err = %#v", err)
	}
	if !aborted {
		t.Fatal("failed multipart upload was not aborted")
	}
}
