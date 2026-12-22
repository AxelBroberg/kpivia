// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
)

var errNoUploads = clientError(http.StatusServiceUnavailable, "Uploads need the metadata database.")

// maxFormField bounds a text field of an upload form.
const maxFormField = 1 << 10

func uploadError(err error) error {
	var he *httpError
	switch {
	case errors.As(err, &he):
		return err
	case errors.Is(err, sources.ErrNotFound):
		return clientError(http.StatusNotFound, "Data source not found.")
	case errors.Is(err, uploads.ErrNotUploads):
		return clientError(http.StatusUnprocessableEntity, "Files can only be uploaded to data sources of the uploads kind.")
	case errors.Is(err, uploads.ErrExists):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, uploads.ErrNotFound):
		return clientError(http.StatusNotFound, err.Error())
	case errors.Is(err, uploads.ErrTooLarge):
		return clientError(http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, uploads.ErrNoPending):
		return clientError(http.StatusNotFound, err.Error())
	case errors.Is(err, uploads.ErrOffset):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, uploads.ErrBusy):
		return clientError(http.StatusTooManyRequests, err.Error())
	case errors.Is(err, datasource.ErrInvalidConfig):
		// Such as a server without a data directory: say what is wrong.
		return clientError(http.StatusUnprocessableEntity,
			strings.TrimPrefix(err.Error(), datasource.ErrInvalidConfig.Error()+": "))
	case errors.Is(err, uploads.ErrInvalid), errors.Is(err, uploads.ErrUnavailable):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return dataSourceError(err)
}

// uploadForm reads a multipart upload. Text fields must come before the
// file, which is staged as soon as it arrives. A form without a file names a
// pending upload (uploadId, fileName). The caller removes the staged file.
func (s *Server) uploadForm(ctx context.Context, id uuid.UUID, r *multipart.Reader) (map[string]string, *uploads.Staged, error) {
	if r == nil {
		return nil, nil, clientError(http.StatusBadRequest, "Send the file as multipart/form-data.")
	}
	fields := map[string]string{}
	var st *uploads.Staged
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if st != nil {
				st.Remove()
			}
			return nil, nil, clientError(http.StatusBadRequest, "The upload form could not be read.")
		}
		name := part.FormName()
		if name == "file" && st == nil {
			st, err = s.deps.Uploads.Stage(ctx, id, part.FileName(), part)
			_ = part.Close()
			if err != nil {
				return nil, nil, uploadError(err)
			}
			continue
		}
		if st != nil {
			// Fields after the file are ignored by design; say so rather
			// than silently using defaults.
			_ = part.Close()
			st.Remove()
			return nil, nil, clientError(http.StatusBadRequest, "Send the form fields before the file.")
		}
		b, err := io.ReadAll(io.LimitReader(part, maxFormField+1))
		_ = part.Close()
		if err != nil || len(b) > maxFormField {
			return nil, nil, clientError(http.StatusBadRequest, "A form field is too long.")
		}
		fields[name] = strings.TrimSpace(string(b))
	}
	if st == nil && fields["uploadId"] != "" {
		upload, err := uuid.Parse(fields["uploadId"])
		if err != nil {
			return nil, nil, clientError(http.StatusBadRequest, "uploadId is not valid.")
		}
		st, err = s.deps.Uploads.StagePending(ctx, id, upload, fields["fileName"])
		if err != nil {
			return nil, nil, uploadError(err)
		}
	}
	if st == nil {
		return nil, nil, clientError(http.StatusBadRequest, "The form has no file.")
	}
	return fields, st, nil
}

func (s *Server) requireUploads(ctx context.Context, level authz.Level, id uuid.UUID) error {
	if s.deps.Uploads == nil {
		return errNoUploads
	}
	return s.requireDataSource(ctx, level, id)
}

// UploadFile implements gen.StrictServerInterface.
func (s *Server) UploadFile(ctx context.Context, req gen.UploadFileRequestObject) (gen.UploadFileResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelEdit, req.DataSourceId); err != nil {
		return nil, err
	}
	fields, st, err := s.uploadForm(ctx, req.DataSourceId, req.Body)
	if err != nil {
		return nil, err
	}
	defer st.Remove()
	in := uploads.LoadInput{Table: fields["table"], Mode: uploads.Mode(fields["mode"])}
	if in.Mode == "" {
		in.Mode = uploads.ModeCreate
	}
	if v := fields["retentionDays"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "retentionDays must be a whole number of days.")
		}
		in.RetentionDays = n
	}
	t, err := s.deps.Uploads.Load(ctx, st, in)
	if err != nil {
		return nil, uploadError(err)
	}
	if upload, err := uuid.Parse(fields["uploadId"]); err == nil {
		// Loaded: a failure to clean up leaves it to expire.
		_ = s.deps.Uploads.DiscardPending(ctx, req.DataSourceId, upload)
	}
	return gen.UploadFile201JSONResponse(toAPIUpload(t)), nil
}

// PreviewUpload implements gen.StrictServerInterface.
func (s *Server) PreviewUpload(ctx context.Context, req gen.PreviewUploadRequestObject) (gen.PreviewUploadResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelEdit, req.DataSourceId); err != nil {
		return nil, err
	}
	_, st, err := s.uploadForm(ctx, req.DataSourceId, req.Body)
	if err != nil {
		return nil, err
	}
	defer st.Remove()
	p, err := s.deps.Uploads.Preview(ctx, st)
	if err != nil {
		return nil, uploadError(err)
	}
	out := gen.PreviewUpload200JSONResponse{Format: gen.UploadPreviewFormat(p.Format), Rows: p.Rows}
	if out.Rows == nil {
		out.Rows = [][]*string{}
	}
	for _, c := range p.Columns {
		out.Columns = append(out.Columns, struct {
			Name string `json:"name"`
			Type string `json:"type"`
		}{Name: c.Name, Type: c.Type})
	}
	return out, nil
}

// BeginUpload implements gen.StrictServerInterface.
func (s *Server) BeginUpload(ctx context.Context, req gen.BeginUploadRequestObject) (gen.BeginUploadResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelEdit, req.DataSourceId); err != nil {
		return nil, err
	}
	if req.Body == nil || req.Body.Size < 1 {
		return nil, clientError(http.StatusUnprocessableEntity, "Give the file's name and size.")
	}
	upload, err := s.deps.Uploads.BeginPending(ctx, req.DataSourceId, req.Body.FileName, req.Body.Size)
	if err != nil {
		return nil, uploadError(err)
	}
	return gen.BeginUpload201JSONResponse{UploadId: upload}, nil
}

// WriteUploadPiece implements gen.StrictServerInterface.
func (s *Server) WriteUploadPiece(ctx context.Context, req gen.WriteUploadPieceRequestObject) (gen.WriteUploadPieceResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelEdit, req.DataSourceId); err != nil {
		return nil, err
	}
	var offset int64
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	n, err := s.deps.Uploads.WritePending(ctx, req.DataSourceId, req.UploadId, offset, req.Body)
	if err != nil {
		return nil, uploadError(err)
	}
	return gen.WriteUploadPiece200JSONResponse{Received: n}, nil
}

// ListUploads implements gen.StrictServerInterface.
func (s *Server) ListUploads(ctx context.Context, req gen.ListUploadsRequestObject) (gen.ListUploadsResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelView, req.DataSourceId); err != nil {
		return nil, err
	}
	tables, err := s.deps.Uploads.List(ctx, req.DataSourceId)
	if err != nil {
		return nil, uploadError(err)
	}
	items := make([]gen.UploadTable, len(tables))
	for i, t := range tables {
		items[i] = toAPIUpload(t)
	}
	return gen.ListUploads200JSONResponse{Items: items}, nil
}

// DropUpload implements gen.StrictServerInterface.
func (s *Server) DropUpload(ctx context.Context, req gen.DropUploadRequestObject) (gen.DropUploadResponseObject, error) {
	if err := s.requireUploads(ctx, authz.LevelEdit, req.DataSourceId); err != nil {
		return nil, err
	}
	if err := s.deps.Uploads.Drop(ctx, req.DataSourceId, req.Table); err != nil {
		return nil, uploadError(err)
	}
	return gen.DropUpload204Response{}, nil
}

func toAPIUpload(t uploads.Table) gen.UploadTable {
	return gen.UploadTable{
		Name: t.Name, FileName: t.FileName, Format: gen.UploadTableFormat(t.Format), RowCount: t.Rows,
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, ExpiresAt: t.ExpiresAt,
	}
}

// uploadDeadline gives upload requests longer to arrive than the server's
// read timeout allows other requests.
func uploadDeadline(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method == http.MethodPost || r.Method == http.MethodPut) && timeout > 0 &&
				strings.HasPrefix(r.URL.Path, "/api/v1/datasources/") && strings.Contains(r.URL.Path, "/uploads") {
				rc := http.NewResponseController(w)
				_ = rc.SetReadDeadline(time.Now().Add(timeout))
				_ = rc.SetWriteDeadline(time.Now().Add(timeout + writeSlack))
			}
			next.ServeHTTP(w, r)
		})
	}
}
