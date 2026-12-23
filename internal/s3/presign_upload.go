package s3

import (
	"context"
	"sort"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// UploadPart is one part reported by S3 for an in-progress multipart upload.
type UploadPart struct {
	PartNumber int32
	ETag       string
	Size       int64
}

// PresignPutObject signs a single PUT URL for a small object.
func (c *Client) PresignPutObject(ctx context.Context, bucket, key, contentType string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	input := &awss3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	req, err := c.presign.PresignPutObject(ctx, input, func(o *awss3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", time.Time{}, classify(ctx, "presign", err)
	}
	return req.URL, time.Now().UTC().Add(ttl), nil
}

// CreateMultipartUpload starts a multipart upload and returns its S3 upload ID.
func (c *Client) CreateMultipartUpload(ctx context.Context, bucket, key, contentType string) (string, error) {
	input := &awss3.CreateMultipartUploadInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	out, err := c.upload.CreateMultipartUpload(ctx, input)
	if err != nil {
		return "", classify(ctx, "upload", err)
	}
	uploadID := aws.ToString(out.UploadId)
	if uploadID == "" {
		return "", &Error{Reason: ReasonUnavailable, Retryable: true, Op: "upload"}
	}
	return uploadID, nil
}

// PresignUploadPart signs a PUT URL for one multipart part.
func (c *Client) PresignUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int32, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	input := &awss3.UploadPartInput{
		Bucket:     aws.String(bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(partNumber),
	}
	req, err := c.presign.PresignUploadPart(ctx, input, func(o *awss3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", time.Time{}, classify(ctx, "presign", err)
	}
	return req.URL, time.Now().UTC().Add(ttl), nil
}

// ListMultipartParts returns every part already stored for an upload.
func (c *Client) ListMultipartParts(ctx context.Context, bucket, key, uploadID string) ([]UploadPart, error) {
	input := &awss3.ListPartsInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MaxParts: aws.Int32(1000),
	}
	parts := make([]UploadPart, 0)
	for {
		out, err := c.upload.ListParts(ctx, input)
		if err != nil {
			return nil, classify(ctx, "upload", err)
		}
		for _, part := range out.Parts {
			parts = append(parts, UploadPart{
				PartNumber: aws.ToInt32(part.PartNumber),
				ETag:       aws.ToString(part.ETag),
				Size:       aws.ToInt64(part.Size),
			})
		}
		if !aws.ToBool(out.IsTruncated) || aws.ToString(out.NextPartNumberMarker) == "" {
			break
		}
		input.PartNumberMarker = out.NextPartNumberMarker
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	return parts, nil
}

// CompleteMultipartUpload finishes an upload using the S3-authoritative part
// list returned by ListMultipartParts.
func (c *Client) CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts []UploadPart) (string, error) {
	if len(parts) == 0 {
		return "", &Error{Reason: ReasonUnavailable, Retryable: false, Op: "upload"}
	}
	sorted := make([]UploadPart, len(parts))
	copy(sorted, parts)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].PartNumber < sorted[j].PartNumber })
	completed := make([]types.CompletedPart, 0, len(sorted))
	for _, part := range sorted {
		completed = append(completed, types.CompletedPart{
			PartNumber: aws.Int32(part.PartNumber),
			ETag:       aws.String(part.ETag),
		})
	}
	out, err := c.upload.CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completed,
		},
	})
	if err != nil {
		return "", classify(ctx, "upload", err)
	}
	return aws.ToString(out.ETag), nil
}

// AbortMultipartUpload removes an unfinished multipart upload.
func (c *Client) AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error {
	_, err := c.upload.AbortMultipartUpload(ctx, &awss3.AbortMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	if err != nil {
		return classify(ctx, "upload", err)
	}
	return nil
}
