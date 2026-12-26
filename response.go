package filago

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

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

// flashSuccess sends a success flash notification when p has a broadcaster. It is
// safe to call on a nil Panel.
func (p *Panel) flashSuccess(r *web.Request, title string) {
	if p != nil && p.broadcaster != nil {
		p.broadcaster.SendFlash(r, notify.Success(title).Build())
	}
}

// applyMiddleware wraps handler in the panel middleware, first registered outermost.
func (p *Panel) applyMiddleware(handler func(*web.Request) *web.Response) web.Handler {
	for i := len(p.middleware) - 1; i >= 0; i-- {
		handler = p.middleware[i](handler)
	}
	return handler
}

// mountFramesForOperation splits a chained operation such as "edit.createOption"
// into the action stack that it names.
func mountFramesForOperation(op, recordKey string) []wire.MountFrame {
	parts := strings.Split(op, ".")
	frames := make([]wire.MountFrame, 0, len(parts))
	for _, part := range parts {
		frames = append(frames, wire.MountFrame{Action: part, RecordKey: recordKey})
	}
	return frames
}

// pathWithin reports whether path is base or a path below it.
func pathWithin(path, base string) bool {
	return path == base || strings.HasPrefix(path, strings.TrimSuffix(base, "/")+"/")
}

// humanizeSlug turns a resource, page, or cluster slug into a display label.
func humanizeSlug(slug string) string {
	return naming.Humanize(slug, "-_/")
}
