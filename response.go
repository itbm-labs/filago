package filago

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/wire"
)

// wantsPlainJSON reports whether r comes from an API client that expects JSON and
// is not an Inertia visit.
func wantsPlainJSON(r *web.Request) bool {
	return r.ExpectsJSON() && r.Header.Get("X-Inertia") == ""
}

// validationErrorResponse returns field errors as a 422 JSON payload.
func validationErrorResponse(errs map[string][]string) *web.Response {
	return web.JSON(map[string]any{
		"wire_version": wire.Version,
		"errors":       errs,
	}).WithStatus(http.StatusUnprocessableEntity)
}

var (
	// errForbidden indicates that the user or the token has no access.
	errForbidden = errors.New("filago: forbidden")
	// errPageNotFound indicates that the panel has no such page, resource, or table feature.
	errPageNotFound = errors.New("filago: not found")
)

// failureResponse returns the response for an error from application code or from storage.
// A value that a model field cannot hold becomes a validation error of that field. The user
// sees the text of any other error only when web.Errorf made it with a 4xx status. All other
// errors are reported to the log.
func failureResponse(r *web.Request, err error) *web.Response {
	if errs := fieldValueErrors(r.Context(), err); errs != nil {
		return validationErrorResponse(errs)
	}
	switch {
	case errors.Is(err, action.ErrActionUnauthorized), errors.Is(err, errForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, action.ErrActionNotFound), errors.Is(err, errPageNotFound), errors.Is(err, data.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

// fieldValueErrors returns the validation error for a *data.FieldValueError in the chain
// of err, or nil.
func fieldValueErrors(ctx context.Context, err error) map[string][]string {
	valueErr, ok := errors.AsType[*data.FieldValueError](err)
	if !ok {
		return nil
	}
	key := "validation.invalid"
	switch {
	case errors.Is(valueErr, data.ErrNumberOutOfRange):
		key = "validation.out_of_range"
	case errors.Is(valueErr, data.ErrNotWholeNumber):
		key = "validation.integer"
	}
	attribute := strings.ToLower(naming.HumanizePath(valueErr.Path))
	panel, _ := CurrentPanel(ctx)
	return map[string][]string{
		valueErr.Path: {panel.message(key, map[string]any{"attribute": attribute})},
	}
}

// flashSuccess sends the message for key as a success notification when p has a
// broadcaster. It is safe to call on a nil Panel.
func (p *Panel) flashSuccess(r *web.Request, key string) {
	if p != nil && p.broadcaster != nil {
		p.broadcaster.SendFlash(r, notify.Success(p.message(key, nil)).Build())
	}
}

// applyMiddleware wraps handler in the panel middleware, first registered outermost.
func (p *Panel) applyMiddleware(handler func(*web.Request) *web.Response) web.Handler {
	for i := len(p.middleware) - 1; i >= 0; i-- {
		handler = p.middleware[i](handler)
	}
	return handler
}

// pathWithin reports whether path is base or a path below it.
func pathWithin(path, base string) bool {
	return path == base || strings.HasPrefix(path, strings.TrimSuffix(base, "/")+"/")
}

// humanizeSlug turns a resource, page, or cluster slug into a display label.
func humanizeSlug(slug string) string {
	return naming.Humanize(slug, "-_/")
}
