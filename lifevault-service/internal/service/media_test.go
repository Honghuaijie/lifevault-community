package service

import (
	"context"
	"testing"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"
)

type mediaUsecaseServiceFake struct {
	prepareFn           func(context.Context, *biz.PrepareUploadInput) (*v1.PrepareUploadReply_Data, error)
	confirmFn           func(context.Context, *biz.ConfirmUploadInput) (*v1.ConfirmUploadReply_Data, error)
	listFn              func(context.Context, int32) (*v1.ListMediaReply_Data, error)
	getFn               func(context.Context, int32) (*v1.GetMediaReply_Data, error)
	createURLFn         func(context.Context, int32, string) (*v1.CreateURLReply_Data, error)
	deleteFn            func(context.Context, int32) (*v1.DeleteMediaReply_Data, error)
	batchDeleteFn       func(context.Context, []int32) (*v1.BatchDeleteMediaReply_Data, error)
	listDeletedFn       func(context.Context, int32) (*v1.ListDeletedMediaReply_Data, error)
	restoreFn           func(context.Context, int32) (*v1.RestoreMediaReply_Data, error)
	permanentlyDeleteFn func(context.Context, int32) (*v1.PermanentlyDeleteMediaReply_Data, error)
	retryProcessingFn   func(context.Context, int32) (*v1.RetryProcessingReply_Data, error)
}

func (f mediaUsecaseServiceFake) PrepareUpload(ctx context.Context, in *biz.PrepareUploadInput) (*v1.PrepareUploadReply_Data, error) {
	return f.prepareFn(ctx, in)
}

func (f mediaUsecaseServiceFake) ConfirmUpload(ctx context.Context, in *biz.ConfirmUploadInput) (*v1.ConfirmUploadReply_Data, error) {
	return f.confirmFn(ctx, in)
}

func (f mediaUsecaseServiceFake) ListMedia(ctx context.Context, eventID int32) (*v1.ListMediaReply_Data, error) {
	return f.listFn(ctx, eventID)
}

func (f mediaUsecaseServiceFake) GetMedia(ctx context.Context, id int32) (*v1.GetMediaReply_Data, error) {
	return f.getFn(ctx, id)
}

func (f mediaUsecaseServiceFake) CreateURL(ctx context.Context, id int32, usage string) (*v1.CreateURLReply_Data, error) {
	return f.createURLFn(ctx, id, usage)
}

func (f mediaUsecaseServiceFake) DeleteMedia(ctx context.Context, id int32) (*v1.DeleteMediaReply_Data, error) {
	return f.deleteFn(ctx, id)
}

func (f mediaUsecaseServiceFake) BatchDeleteMedia(ctx context.Context, ids []int32) (*v1.BatchDeleteMediaReply_Data, error) {
	return f.batchDeleteFn(ctx, ids)
}

func (f mediaUsecaseServiceFake) ListDeletedMedia(ctx context.Context, eventID int32) (*v1.ListDeletedMediaReply_Data, error) {
	return f.listDeletedFn(ctx, eventID)
}

func (f mediaUsecaseServiceFake) RestoreMedia(ctx context.Context, id int32) (*v1.RestoreMediaReply_Data, error) {
	return f.restoreFn(ctx, id)
}

func (f mediaUsecaseServiceFake) PermanentlyDeleteMedia(ctx context.Context, id int32) (*v1.PermanentlyDeleteMediaReply_Data, error) {
	return f.permanentlyDeleteFn(ctx, id)
}

func (f mediaUsecaseServiceFake) RetryProcessing(ctx context.Context, id int32) (*v1.RetryProcessingReply_Data, error) {
	return f.retryProcessingFn(ctx, id)
}

func newTestMediaService(uc mediaUsecase) *MediaService {
	return newMediaServiceWithUsecase(uc)
}

func TestMediaServiceRejectsNilRequests(t *testing.T) {
	svc := newTestMediaService(mediaUsecaseServiceFake{})
	tests := []struct {
		name string
		call func() (interface{}, error)
	}{
		{name: "prepare", call: func() (interface{}, error) { return svc.PrepareUpload(context.Background(), nil) }},
		{name: "confirm", call: func() (interface{}, error) { return svc.ConfirmUpload(context.Background(), nil) }},
		{name: "list", call: func() (interface{}, error) { return svc.ListMedia(context.Background(), nil) }},
		{name: "get", call: func() (interface{}, error) { return svc.GetMedia(context.Background(), nil) }},
		{name: "create url", call: func() (interface{}, error) { return svc.CreateURL(context.Background(), nil) }},
		{name: "delete", call: func() (interface{}, error) { return svc.DeleteMedia(context.Background(), nil) }},
		{name: "batch delete", call: func() (interface{}, error) { return svc.BatchDeleteMedia(context.Background(), nil) }},
		{name: "deleted list", call: func() (interface{}, error) { return svc.ListDeletedMedia(context.Background(), nil) }},
		{name: "restore", call: func() (interface{}, error) { return svc.RestoreMedia(context.Background(), nil) }},
		{name: "permanent delete", call: func() (interface{}, error) { return svc.PermanentlyDeleteMedia(context.Background(), nil) }},
		{name: "retry", call: func() (interface{}, error) { return svc.RetryProcessing(context.Background(), nil) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.call()
			assertMediaServiceErrorCode(t, err, httpErrors.ErrInvalidRequestBody)
		})
	}
}

func TestMediaServiceBatchDeleteMediaMapsIDsAndReply(t *testing.T) {
	svc := newTestMediaService(mediaUsecaseServiceFake{
		batchDeleteFn: func(_ context.Context, ids []int32) (*v1.BatchDeleteMediaReply_Data, error) {
			if len(ids) != 2 || ids[0] != 11 || ids[1] != 12 {
				t.Fatalf("unexpected ids: %+v", ids)
			}
			return &v1.BatchDeleteMediaReply_Data{Total: 2}, nil
		},
	})

	reply, err := svc.BatchDeleteMedia(context.Background(), &v1.BatchDeleteMediaRequest{Ids: []int32{11, 12}})
	if err != nil {
		t.Fatalf("BatchDeleteMedia() error = %v", err)
	}
	if reply.Code != 0 || reply.Message != successMessage("BatchDeleteMedia") || reply.Data.GetTotal() != 2 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}

func TestMediaServiceBatchDeleteMediaRejectsEmptyIDs(t *testing.T) {
	called := false
	svc := newTestMediaService(mediaUsecaseServiceFake{
		batchDeleteFn: func(context.Context, []int32) (*v1.BatchDeleteMediaReply_Data, error) {
			called = true
			return nil, nil
		},
	})

	if _, err := svc.BatchDeleteMedia(context.Background(), &v1.BatchDeleteMediaRequest{}); err != nil {
		assertMediaServiceErrorCode(t, err, httpErrors.ErrMissingRequiredField)
	} else {
		t.Fatal("BatchDeleteMedia() error = nil, want missing ids")
	}
	if called {
		t.Fatal("usecase called for empty ids")
	}
}

func TestMediaServiceValidatesIDsAndUsageBeforeUsecase(t *testing.T) {
	called := false
	svc := newTestMediaService(mediaUsecaseServiceFake{
		listFn: func(context.Context, int32) (*v1.ListMediaReply_Data, error) {
			called = true
			return nil, nil
		},
		createURLFn: func(context.Context, int32, string) (*v1.CreateURLReply_Data, error) {
			called = true
			return nil, nil
		},
	})

	if _, err := svc.ListMedia(context.Background(), &v1.ListMediaRequest{}); err != nil {
		assertMediaServiceErrorCode(t, err, httpErrors.ErrInvalidID)
	} else {
		t.Fatal("ListMedia() error = nil, want invalid ID")
	}
	if _, err := svc.CreateURL(context.Background(), &v1.CreateURLRequest{Id: 1, Usage: "unknown"}); err != nil {
		assertMediaServiceErrorCode(t, err, httpErrors.ErrInvalidParam)
	} else {
		t.Fatal("CreateURL() error = nil, want invalid usage")
	}
	if called {
		t.Fatal("usecase called for invalid service request")
	}
}

func TestMediaServicePrepareUploadMapsRequestAndEnvelope(t *testing.T) {
	svc := newTestMediaService(mediaUsecaseServiceFake{
		prepareFn: func(_ context.Context, in *biz.PrepareUploadInput) (*v1.PrepareUploadReply_Data, error) {
			if in.EventID != 7 || in.OriginalName != "photo.JPG" || in.MimeType != "IMAGE/JPEG" || in.SizeBytes != 12 || in.Fingerprint != "hash" {
				t.Fatalf("unexpected input: %+v", in)
			}
			return &v1.PrepareUploadReply_Data{UploadId: "u1"}, nil
		},
	})
	reply, err := svc.PrepareUpload(context.Background(), &v1.PrepareUploadRequest{
		EventId:      7,
		OriginalName: "photo.JPG",
		MimeType:     "IMAGE/JPEG",
		SizeBytes:    12,
		Fingerprint:  "hash",
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if reply.Code != 0 || reply.Message != successMessage("PrepareUpload") || reply.Data.GetUploadId() != "u1" {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}

func TestMediaServiceNormalizesCreateURLUsage(t *testing.T) {
	svc := newTestMediaService(mediaUsecaseServiceFake{
		createURLFn: func(_ context.Context, id int32, usage string) (*v1.CreateURLReply_Data, error) {
			if id != 9 || usage != "preview" {
				t.Fatalf("unexpected args: id=%d usage=%q", id, usage)
			}
			return &v1.CreateURLReply_Data{Usage: usage, Url: "https://example.test"}, nil
		},
	})
	reply, err := svc.CreateURL(context.Background(), &v1.CreateURLRequest{Id: 9, Usage: " Preview "})
	if err != nil {
		t.Fatalf("CreateURL() error = %v", err)
	}
	if reply.Code != 0 || reply.Data.GetUsage() != "preview" {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}

func TestMediaServicePropagatesUsecaseError(t *testing.T) {
	want := httpErrors.E(httpErrors.ErrDependencyUnavailable)
	svc := newTestMediaService(mediaUsecaseServiceFake{
		getFn: func(context.Context, int32) (*v1.GetMediaReply_Data, error) { return nil, want },
	})
	reply, err := svc.GetMedia(context.Background(), &v1.GetMediaRequest{Id: 1})
	if reply != nil {
		t.Fatalf("reply = %+v, want nil", reply)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != want.Code {
		t.Fatalf("error = %v, want code %d", err, want.Code)
	}
}

func assertMediaServiceErrorCode(t *testing.T, err error, want httpErrors.CodeDef) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want code %d", want.Code)
	}
	if got := httpErrors.FromError(err); got == nil || got.Code != want.Code {
		t.Fatalf("error = %v, want code %d", err, want.Code)
	}
}
