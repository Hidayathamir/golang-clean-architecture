package storage

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/bucketname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/imagekit"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

type s3Engine struct {
	Cfg         *config.Config
	AWSS3Client *s3.Client
}

func (c *s3Engine) UploadImage(ctx context.Context, req dto.S3UploadImageRequest) (url string, err error) {
	_, err = c.AWSS3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &bucketname.Image,
		Key:    &req.Key,
		Body:   req.Body,
		// The reason the type is set is because a browser downloads a file without one, and does not show it.
		ContentType: &req.ContentType,
	})
	if err != nil {
		return "", errkit.AddFuncName(err, "storage.(*s3Engine).UploadImage")
	}

	baseEndpoint := c.Cfg.GetAWSBrowserEndpoint()
	url = s3key.ImageURL(baseEndpoint, req.Key)

	return url, nil
}

func (c *s3Engine) PresignUploadImage(ctx context.Context, req dto.S3PresignUploadRequest) (dto.S3PresignUploadResponse, error) {
	presigner := s3.NewPresignClient(c.AWSS3Client)

	// The reason uploads are create-only is because the signed URL outlives confirmation, so a second PUT could replace validated bytes.
	createOnly := "*"
	input := &s3.PutObjectInput{
		Bucket:      &bucketname.Image,
		Key:         &req.Key,
		ContentType: &req.ContentType,
		IfNoneMatch: &createOnly,
	}
	if req.ContentLength > 0 {
		input.ContentLength = &req.ContentLength
	}

	presigned, err := presigner.PresignPutObject(ctx, input, s3.WithPresignExpires(req.ExpiresIn))
	if err != nil {
		return dto.S3PresignUploadResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).PresignUploadImage")
	}

	uploadURL := presigned.URL
	if external := c.Cfg.GetAWSExternalEndpoint(); external != "" {
		uploadURL = s3key.RewritePresignURL(uploadURL, c.Cfg.GetAWSBaseEndpoint(), external)
	}

	return dto.S3PresignUploadResponse{UploadURL: uploadURL, Key: req.Key}, nil
}

func (c *s3Engine) PresignRead(ctx context.Context, req dto.S3PresignReadRequest) (dto.S3PresignReadResponse, error) {
	presigner := s3.NewPresignClient(c.AWSS3Client)
	external := c.Cfg.GetAWSExternalEndpoint()

	res := dto.S3PresignReadResponse{URLs: make([]string, 0, len(req.Keys))}
	for _, key := range req.Keys {
		presigned, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{
			Bucket: &bucketname.Image,
			Key:    &key,
		}, s3.WithPresignExpires(req.ExpiresIn))
		if err != nil {
			return dto.S3PresignReadResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).PresignRead")
		}

		readURL := presigned.URL
		if external != "" {
			readURL = s3key.RewritePresignURL(readURL, c.Cfg.GetAWSBaseEndpoint(), external)
		}
		res.URLs = append(res.URLs, readURL)
	}

	return res, nil
}

func (c *s3Engine) ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error) {
	out, err := c.AWSS3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &bucketname.Image,
		Key:    &req.Key,
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound") {
			return dto.S3ObjectExistsResponse{Exists: false}, nil
		}
		return dto.S3ObjectExistsResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).ObjectExists")
	}
	defer func() { _ = out.Body.Close() }()

	res := dto.S3ObjectExistsResponse{Exists: true}
	if out.ContentLength != nil {
		res.Size = *out.ContentLength
	}
	maxBytes := c.Cfg.GetEffectiveImageMaxUploadBytes()
	if res.Size > maxBytes {
		return res, nil
	}

	data, err := io.ReadAll(io.LimitReader(out.Body, maxBytes+1))
	if err != nil {
		return dto.S3ObjectExistsResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).ObjectExists")
	}
	res.Size = int64(len(data))
	detected := imagekit.DetectType(data)
	res.ValidImage = detected != "" && out.ContentType != nil && strings.EqualFold(detected, *out.ContentType)
	return res, nil
}

func (c *s3Engine) DeleteObject(ctx context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error) {
	_, err := c.AWSS3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: &req.Bucket,
		Key:    &req.Key,
	})
	if err != nil {
		return dto.S3DeleteObjectResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).DeleteObject")
	}

	return dto.S3DeleteObjectResponse{Deleted: true}, nil
}
