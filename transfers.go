package filago

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

type uploadStageInput struct {
	File *web.Upload `json:"file"`
}

func (p *Panel) handleUploadStage(r *web.Request) *web.Response {
	if p.uploadStager == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	input, err := r.Bind[uploadStageInput]()
	if err != nil || input.File == nil {
		return web.Abort(http.StatusBadRequest)
	}
	file, err := input.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	user, _ := CurrentUser(r.Context())
	token, meta, err := p.uploadStager.Stage(r.Context(), user.FilagoID(), input.File.Name, input.File.ContentType(), file)
	switch {
	case errors.Is(err, schema.ErrUploadTooLarge):
		return uploadRejected(p.text("The file is too large."))
	case errors.Is(err, schema.ErrUploadDisallowedMIME):
		return uploadRejected(p.text("This file type is not allowed."))
	case err != nil:
		return web.Fail(err)
	}
	return web.Created(wire.UploadStageResponse{
		WireVersion: wire.Version,
		Token:       token,
		Meta:        meta,
	})
}

func uploadRejected(message string) *web.Response {
	return web.JSON(map[string]any{"wire_version": wire.Version, "error": message}).WithStatus(http.StatusUnprocessableEntity)
}

// stagedUploadFailure returns the response for an error about the staged file of a token.
func stagedUploadFailure(err error) *web.Response {
	switch {
	case errors.Is(err, schema.ErrUploadOwnerMismatch), errors.Is(err, schema.ErrUploadTokenInvalid), errors.Is(err, schema.ErrUploadExpired):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, fs.ErrNotExist):
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

// canRunScripts reports whether a browser can run scripts that a file of this type contains.
func canRunScripts(mime string) bool {
	mime = strings.ToLower(mime)
	return strings.Contains(mime, "html") || strings.Contains(mime, "xml") || strings.Contains(mime, "svg") || strings.Contains(mime, "script")
}

func (p *Panel) handleUploadPreview(r *web.Request) *web.Response {
	previewer, ok := p.uploadStager.(schema.UploadPreviewer)
	if !ok {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	content, meta, err := previewer.Preview(r.Context(), user.FilagoID(), r.PathValue("token"))
	if err != nil {
		return stagedUploadFailure(err)
	}
	res := web.Attachment(meta.Name, content).
		WithHeader("Content-Type", meta.MIME).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Content-Security-Policy", "sandbox")
	if !canRunScripts(meta.MIME) {
		res.Header.Del("Content-Disposition") // The browser shows the file in the page.
	}
	return res
}

func (p *Panel) handleUploadDelete(r *web.Request) *web.Response {
	if p.uploadStager == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	if err := p.uploadStager.DeleteTemp(r.Context(), user.FilagoID(), r.PathValue("token")); err != nil {
		return stagedUploadFailure(err)
	}
	return web.NoContent()
}

func (p *Panel) handleExportDownload(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	export, err := action.FindExport(r.Context(), r.URL.Query().Get("id"), user.FilagoID(), CurrentTenantID(r.Context()))
	if err != nil {
		return transferFailure(err)
	}
	if export.FileName == "" {
		return web.Abort(http.StatusNotFound)
	}
	return downloadFile(r.Context(), export.FileDisk, export.FileName, path.Base(export.FileName))
}

func (p *Panel) handleImportFailed(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	record, err := action.FindImport(r.Context(), r.URL.Query().Get("id"), user.FilagoID(), CurrentTenantID(r.Context()))
	if err != nil {
		return transferFailure(err)
	}
	return downloadFile(r.Context(), "", action.FailedRowsPath(record.ID), fmt.Sprintf("import-%s-failed-rows.csv", record.ID))
}

// transferFailure returns the response for an error about an import or export of the user.
func transferFailure(err error) *web.Response {
	if errors.Is(err, action.ErrTransferNotFound) || errors.Is(err, fs.ErrNotExist) {
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

// downloadFile streams a stored file. An empty disk is the default disk of the application.
func downloadFile(ctx context.Context, disk, filePath, name string) *web.Response {
	source := storage.From(ctx)
	if disk != "" {
		source = source.Disk(disk)
	}
	file, err := source.ReadStream(ctx, filePath)
	if err != nil {
		return transferFailure(err)
	}
	return web.Attachment(name, file).WithHeader("X-Content-Type-Options", "nosniff")
}
