// Package s3 is the narrow S3-compatible object-store client MedRouter uses to
// browse dataset contents. It wraps aws-sdk-go-v2 and exposes only the three
// operations the dataset file browser needs: list a "directory" one level at a
// time, stat an object, and sign a short-lived download URL.
//
// Errors are classified into the stable reasons the API exposes; messages never
// carry response bodies, bucket names or credentials.
package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithy "github.com/aws/smithy-go"
)

// Stable reasons returned to the API layer. The frontend translates them.
const (
	ReasonAuth        = "S3_AUTH"
	ReasonNotFound    = "NOT_FOUND"
	ReasonUnavailable = "S3_UNAVAILABLE"
	ReasonTimeout     = "TIMEOUT"
	ReasonTooLarge    = "FILE_TOO_LARGE"
)

// Error is a classified S3 failure. Error() is safe to log: it never contains
// a response body, an object key or credentials.
type Error struct {
	Reason    string
	Status    int
	Retryable bool
	Code      string
	Op        string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return fmt.Sprintf("s3 %s: %s (%s)", e.Op, e.Reason, e.Code)
	}
	return fmt.Sprintf("s3 %s: %s", e.Op, e.Reason)
}

// Object is one stored object (or a stat result).
type Object struct {
	Key          string
	Size         int64
	ETag         string
	LastModified time.Time
}

// ListPage is one page of a delimiter-based listing.
type ListPage struct {
	// Prefixes are the common prefixes (sub-directories), as full keys ending
	// in "/".
	Prefixes []string
	Objects  []Object
	// NextToken is empty when there are no more pages.
	NextToken string
	Truncated bool
}

// RangeObject is a partial read of one object. Body must be closed by the
// caller; TotalSize is the size of the whole object, not of Body.
type RangeObject struct {
	Body        io.ReadCloser
	TotalSize   int64
	ContentType string
	ETag        string
}

// Options configures a Client. Endpoint is optional: leave it empty to use the
// standard AWS S3 endpoint for Region (for example on real AWS), or set it to
// an absolute http(s) URL for Ceph RGW and other S3-compatible stores.
type Options struct {
	Endpoint  string
	Region    string
	PathStyle bool
	// PublicEndpoint, when set, is used only to sign presigned URLs. List, Head
	// and GetRange keep using Endpoint, which can stay on the internal network
	// while browsers reach the signed URL through a public or CDN hostname.
	PublicEndpoint  string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	// HTTPClient is used for metadata calls (List, Head) and for presigning.
	HTTPClient *http.Client
	// StreamHTTPClient is used for GetRange only. It should not carry a total
	// request timeout: a timeout there aborts a body that is still being read.
	// Leave nil to reuse HTTPClient.
	StreamHTTPClient *http.Client
	// UploadHTTPClient is used for multipart uploads. Like StreamHTTPClient it
	// must not carry a total request timeout, since one part can take minutes
	// on a slow link. Leave nil to reuse StreamHTTPClient.
	UploadHTTPClient *http.Client
}

// Client talks to one S3-compatible endpoint.
type Client struct {
	core    *awss3.Client
	stream  *awss3.Client
	upload  *awss3.Client
	presign *awss3.PresignClient
}

// Upload limits. The MinIO Client's MC_UPLOAD_MULTIPART_* settings map onto
// these: a part is at most 8 MiB and at most 8 parts upload at once.
const (
	MinUploadPartSize = 5 << 20
	MaxUploadPartSize = 8 << 20
	maxMultipartParts = 10000
	MaxUploadThreads  = 8
)

// UploadOptions configures one object upload.
type UploadOptions struct {
	Bucket      string
	Key         string
	ContentType string
	// Size is the expected body length, or a negative value when unknown.
	Size        int64
	PartSize    int64
	Concurrency int
}

// UploadResult describes the stored object.
type UploadResult struct {
	Bucket string
	Key    string
	Size   int64
	Parts  int
	ETag   string
}

// New validates the options and builds a client. Empty credentials mean
// anonymous access, which only works for public buckets.
func New(opts Options) (*Client, error) {
	endpoint, err := normalizeEndpoint(opts.Endpoint)
	if err != nil {
		return nil, err
	}
	presignEndpoint := endpoint
	if strings.TrimSpace(opts.PublicEndpoint) != "" {
		presignEndpoint, err = normalizeEndpoint(opts.PublicEndpoint)
		if err != nil {
			return nil, fmt.Errorf("s3 public endpoint: %w", err)
		}
	}

	region := strings.TrimSpace(opts.Region)
	if region == "" {
		region = "us-east-1"
	}

	accessKey := strings.TrimSpace(opts.AccessKeyID)
	secretKey := strings.TrimSpace(opts.SecretAccessKey)
	var provider aws.CredentialsProvider = aws.AnonymousCredentials{}
	if accessKey != "" || secretKey != "" {
		if accessKey == "" || secretKey == "" {
			return nil, fmt.Errorf("s3 credentials need both an access key id and a secret access key")
		}
		provider = credentials.NewStaticCredentialsProvider(accessKey, secretKey, strings.TrimSpace(opts.SessionToken))
	}

	newCore := func(endpoint string, httpClient *http.Client) *awss3.Client {
		cfg := aws.Config{
			Region:      region,
			Credentials: provider,
		}
		if httpClient != nil {
			cfg.HTTPClient = httpClient
		}
		return awss3.NewFromConfig(cfg, func(o *awss3.Options) {
			if endpoint != "" {
				o.BaseEndpoint = aws.String(endpoint)
			}
			o.UsePathStyle = opts.PathStyle
		})
	}

	streamHTTP := opts.StreamHTTPClient
	if streamHTTP == nil {
		streamHTTP = opts.HTTPClient
	}
	uploadHTTP := opts.UploadHTTPClient
	if uploadHTTP == nil {
		uploadHTTP = streamHTTP
	}
	core := newCore(endpoint, opts.HTTPClient)
	presignCore := core
	if presignEndpoint != endpoint {
		presignCore = newCore(presignEndpoint, opts.HTTPClient)
	}

	return &Client{
		core:    core,
		stream:  newCore(endpoint, streamHTTP),
		upload:  newCore(endpoint, uploadHTTP),
		presign: awss3.NewPresignClient(presignCore),
	}, nil
}

// normalizeEndpoint validates an optional absolute http(s) URL.
func normalizeEndpoint(raw string) (string, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(raw), "/")
	if endpoint == "" {
		return "", nil
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("s3 endpoint must be an absolute http(s) URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("s3 endpoint must use http or https")
	}
	return endpoint, nil
}

// List returns one level of bucket contents under prefix. A non-empty
// delimiter groups keys into common prefixes instead of enumerating every key.
func (c *Client) List(ctx context.Context, bucket, prefix, delimiter, token string, maxKeys int32) (*ListPage, error) {
	input := &awss3.ListObjectsV2Input{
		Bucket:  aws.String(bucket),
		MaxKeys: aws.Int32(maxKeys),
	}
	if prefix != "" {
		input.Prefix = aws.String(prefix)
	}
	if delimiter != "" {
		input.Delimiter = aws.String(delimiter)
	}
	if token != "" {
		input.ContinuationToken = aws.String(token)
	}

	out, err := c.core.ListObjectsV2(ctx, input)
	if err != nil {
		return nil, classify(ctx, "list", err)
	}

	page := &ListPage{
		Truncated: aws.ToBool(out.IsTruncated),
		NextToken: aws.ToString(out.NextContinuationToken),
	}
	for _, p := range out.CommonPrefixes {
		if key := aws.ToString(p.Prefix); key != "" {
			page.Prefixes = append(page.Prefixes, key)
		}
	}
	for _, o := range out.Contents {
		key := aws.ToString(o.Key)
		if key == "" {
			continue
		}
		page.Objects = append(page.Objects, Object{
			Key:          key,
			Size:         aws.ToInt64(o.Size),
			ETag:         strings.Trim(aws.ToString(o.ETag), `"`),
			LastModified: aws.ToTime(o.LastModified),
		})
	}
	return page, nil
}

// Head returns object metadata and reports the same NOT_FOUND reason as List
// when the key does not exist.
func (c *Client) Head(ctx context.Context, bucket, key string) (Object, error) {
	out, err := c.core.HeadObject(ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return Object{}, classify(ctx, "head", err)
	}
	return Object{
		Key:          key,
		Size:         aws.ToInt64(out.ContentLength),
		ETag:         strings.Trim(aws.ToString(out.ETag), `"`),
		LastModified: aws.ToTime(out.LastModified),
	}, nil
}

// GetRange reads at most length bytes starting at offset. It always sends a
// Range header, so a preview of a multi-gigabyte object transfers only the
// requested window. The caller must close Body.
func (c *Client) GetRange(ctx context.Context, bucket, key string, offset, length int64) (*RangeObject, error) {
	if offset < 0 {
		return nil, fmt.Errorf("s3 range: negative offset")
	}
	if length <= 0 {
		return nil, fmt.Errorf("s3 range: length must be positive")
	}
	out, err := c.stream.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Range:  aws.String(fmt.Sprintf("bytes=%d-%d", offset, offset+length-1)),
	})
	if err != nil {
		return nil, classify(ctx, "range", err)
	}
	total := contentRangeTotal(aws.ToString(out.ContentRange))
	if total <= 0 {
		total = aws.ToInt64(out.ContentLength)
	}
	return &RangeObject{
		Body:        out.Body,
		TotalSize:   total,
		ContentType: aws.ToString(out.ContentType),
		ETag:        strings.Trim(aws.ToString(out.ETag), `"`),
	}, nil
}

// contentRangeTotal parses the total size out of "bytes 0-99/1234".
func contentRangeTotal(header string) int64 {
	_, total, ok := strings.Cut(header, "/")
	if !ok {
		return 0
	}
	value, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

// PresignGet returns a time-limited GET URL for a single object.
func (c *Client) PresignGet(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	req, err := c.presign.PresignGetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}, func(o *awss3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", classify(ctx, "presign", err)
	}
	return req.URL, nil
}

// DeleteObject removes one object. S3 treats deleting a missing key as
// success, so callers can make cleanup idempotent.
func (c *Client) DeleteObject(ctx context.Context, bucket, key string) error {
	if strings.TrimSpace(bucket) == "" || strings.TrimSpace(key) == "" {
		return fmt.Errorf("s3 delete: bucket and key are required")
	}
	_, err := c.core.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return classify(ctx, "delete", err)
	}
	return nil
}

// Upload streams body into bucket/key. Multipart parts are uploaded in
// parallel with a bounded pool of PartSize buffers, so memory stays at
// concurrency * PartSize regardless of file size. A failed upload is aborted
// so no incomplete parts remain in the bucket.
func (c *Client) Upload(ctx context.Context, body io.Reader, opts UploadOptions) (UploadResult, error) {
	if strings.TrimSpace(opts.Bucket) == "" || strings.TrimSpace(opts.Key) == "" {
		return UploadResult{}, fmt.Errorf("s3 upload: bucket and key are required")
	}
	if body == nil {
		return UploadResult{}, fmt.Errorf("s3 upload: body is required")
	}
	partSize := opts.PartSize
	if partSize <= 0 {
		partSize = MaxUploadPartSize
	}
	if partSize < MinUploadPartSize {
		partSize = MinUploadPartSize
	}
	if partSize > MaxUploadPartSize {
		partSize = MaxUploadPartSize
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = MaxUploadThreads
	}
	if concurrency > MaxUploadThreads {
		concurrency = MaxUploadThreads
	}

	// An empty known-size object cannot be multipart-uploaded: S3 requires at
	// least one part. Store it with a plain PUT instead.
	if opts.Size == 0 {
		input := &awss3.PutObjectInput{
			Bucket:        aws.String(opts.Bucket),
			Key:           aws.String(opts.Key),
			Body:          bytes.NewReader(nil),
			ContentLength: aws.Int64(0),
		}
		if opts.ContentType != "" {
			input.ContentType = aws.String(opts.ContentType)
		}
		out, err := c.upload.PutObject(ctx, input)
		if err != nil {
			return UploadResult{}, classify(ctx, "upload", err)
		}
		return UploadResult{Bucket: opts.Bucket, Key: opts.Key, ETag: strings.Trim(aws.ToString(out.ETag), `"`)}, nil
	}

	createInput := &awss3.CreateMultipartUploadInput{
		Bucket: aws.String(opts.Bucket),
		Key:    aws.String(opts.Key),
	}
	if opts.ContentType != "" {
		createInput.ContentType = aws.String(opts.ContentType)
	}
	created, err := c.upload.CreateMultipartUpload(ctx, createInput)
	if err != nil {
		return UploadResult{}, classify(ctx, "upload", err)
	}
	uploadID := aws.ToString(created.UploadId)
	if uploadID == "" {
		return UploadResult{}, &Error{Reason: ReasonUnavailable, Retryable: true, Op: "upload"}
	}

	abort := func() {
		abortCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = c.upload.AbortMultipartUpload(abortCtx, &awss3.AbortMultipartUploadInput{
			Bucket:   aws.String(opts.Bucket),
			Key:      aws.String(opts.Key),
			UploadId: aws.String(uploadID),
		})
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	buffers := make(chan []byte, concurrency)
	for i := 0; i < concurrency; i++ {
		buffers <- make([]byte, partSize)
	}
	sem := make(chan struct{}, concurrency)

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		parts     []types.CompletedPart
		firstErr  error
		partNum   int32
		totalSize int64
	)
	fail := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
	}

readLoop:
	for {
		var buf []byte
		select {
		case buf = <-buffers:
		case <-uploadCtx.Done():
			fail(classify(uploadCtx, "upload", uploadCtx.Err()))
			break readLoop
		}
		type readResult struct {
			n   int
			err error
		}
		readDone := make(chan readResult, 1)
		go func(target []byte) {
			n, err := io.ReadFull(body, target)
			readDone <- readResult{n: n, err: err}
		}(buf)
		var n int
		var readErr error
		select {
		case result := <-readDone:
			n, readErr = result.n, result.err
		case <-uploadCtx.Done():
			// Unblock a reader waiting on the request stream so cancellation
			// (client disconnect or a failed part) does not hang the handler.
			if closer, ok := body.(io.Closer); ok {
				_ = closer.Close()
			}
			fail(classify(uploadCtx, "upload", uploadCtx.Err()))
			break readLoop
		}
		if n == 0 {
			buffers <- buf
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				fail(readErr)
			}
			break
		}
		partNum++
		if partNum > maxMultipartParts {
			buffers <- buf
			fail(&Error{Reason: ReasonTooLarge, Op: "upload"})
			break
		}
		pn := partNum
		data := buf[:n]
		totalSize += int64(n)
		select {
		case sem <- struct{}{}:
		case <-uploadCtx.Done():
			buffers <- buf[:cap(buf)]
			break readLoop
		}
		if uploadCtx.Err() != nil {
			buffers <- buf[:cap(buf)]
			break readLoop
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				buffers <- data[:cap(data)]
				<-sem
			}()
			out, err := c.upload.UploadPart(uploadCtx, &awss3.UploadPartInput{
				Bucket:        aws.String(opts.Bucket),
				Key:           aws.String(opts.Key),
				UploadId:      aws.String(uploadID),
				PartNumber:    aws.Int32(pn),
				Body:          bytes.NewReader(data),
				ContentLength: aws.Int64(int64(len(data))),
			})
			if err != nil {
				fail(classify(uploadCtx, "upload", err))
				return
			}
			mu.Lock()
			parts = append(parts, types.CompletedPart{
				ETag:       out.ETag,
				PartNumber: aws.Int32(pn),
			})
			mu.Unlock()
		}()
		if readErr != nil {
			if errors.Is(readErr, io.ErrUnexpectedEOF) || errors.Is(readErr, io.EOF) {
				break
			}
			fail(readErr)
			break
		}
	}
	wg.Wait()
	if firstErr != nil {
		abort()
		return UploadResult{}, firstErr
	}
	if ctx.Err() != nil {
		abort()
		return UploadResult{}, classify(ctx, "upload", ctx.Err())
	}
	if len(parts) == 0 {
		// Unknown-size stream that turned out to be empty.
		abort()
		out, err := c.upload.PutObject(ctx, &awss3.PutObjectInput{
			Bucket:        aws.String(opts.Bucket),
			Key:           aws.String(opts.Key),
			Body:          bytes.NewReader(nil),
			ContentLength: aws.Int64(0),
		})
		if err != nil {
			return UploadResult{}, classify(ctx, "upload", err)
		}
		return UploadResult{Bucket: opts.Bucket, Key: opts.Key, ETag: strings.Trim(aws.ToString(out.ETag), `"`)}, nil
	}
	// CompleteMultipartUpload requires parts in ascending part-number order.
	for i := 1; i < len(parts); i++ {
		for j := i; j > 0 && aws.ToInt32(parts[j-1].PartNumber) > aws.ToInt32(parts[j].PartNumber); j-- {
			parts[j-1], parts[j] = parts[j], parts[j-1]
		}
	}
	completed, err := c.upload.CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket:   aws.String(opts.Bucket),
		Key:      aws.String(opts.Key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: parts,
		},
	})
	if err != nil {
		abort()
		return UploadResult{}, classify(ctx, "upload", err)
	}
	return UploadResult{
		Bucket: opts.Bucket,
		Key:    opts.Key,
		Size:   totalSize,
		Parts:  len(parts),
		ETag:   strings.Trim(aws.ToString(completed.ETag), `"`),
	}, nil
}

// classify maps SDK and transport failures onto stable reasons. It deliberately
// discards service messages and response bodies.
func classify(ctx context.Context, op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Error{Reason: ReasonTimeout, Retryable: true, Op: op}
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return &Error{Reason: ReasonTimeout, Retryable: true, Op: op}
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &Error{Reason: ReasonTimeout, Retryable: true, Op: op}
	}

	code := ""
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code = apiErr.ErrorCode()
	}

	status := 0
	var respErr *awshttp.ResponseError
	if errors.As(err, &respErr) {
		status = respErr.HTTPStatusCode()
	}

	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &Error{Reason: ReasonAuth, Status: status, Retryable: false, Code: code, Op: op}
	case status == http.StatusNotFound || status == http.StatusRequestedRangeNotSatisfiable ||
		code == "NoSuchKey" || code == "NoSuchBucket" || code == "NotFound" || code == "InvalidRange":
		return &Error{Reason: ReasonNotFound, Status: http.StatusNotFound, Retryable: false, Code: code, Op: op}
	default:
		return &Error{Reason: ReasonUnavailable, Status: status, Retryable: true, Code: code, Op: op}
	}
}
