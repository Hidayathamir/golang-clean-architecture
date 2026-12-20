package storage

import (
	"context"
	"errors"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/bucketname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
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

	input := &s3.PutObjectInput{
		Bucket:      &bucketname.Image,
		Key:         &req.Key,
		ContentType: &req.ContentType,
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

func (c *s3Engine) ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error) {
	out, err := c.AWSS3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: &bucketname.Image,
		Key:    &req.Key,
	})
	if err == nil {
		var size int64
		if out.ContentLength != nil {
			size = *out.ContentLength
		}
		return dto.S3ObjectExistsResponse{Exists: true, Size: size}, nil
	}

	var apiErr smithy.APIError
	if errors.As(err, &apiErr) && apiErr.ErrorCode() == "NotFound" {
		return dto.S3ObjectExistsResponse{Exists: false}, nil
	}

	return dto.S3ObjectExistsResponse{}, errkit.AddFuncName(err, "storage.(*s3Engine).ObjectExists")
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
