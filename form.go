package filago

import (
	"errors"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/schema"
)

// formBody is the JSON body that a form sends.
type formBody struct {
	State         map[string]any `json:"state"`
	CreateAnother bool           `json:"create_another"`
}

// decodeFormBody returns the body of r. A body without a state is an error, because it would
// save an empty record.
func decodeFormBody(r *web.Request) (formBody, error) {
	var body formBody
	if err := r.JSONInto(&body); err != nil {
		return body, err
	}
	if body.State == nil {
		return body, errors.New("filago: the body has no state")
	}
	return body, nil
}

// saveForm validates ec.State against bp and gives save the values that the user may change,
// with the uploads in permanent storage. A form without a blueprint has no rules, so save gets
// the state as the client sent it. The response is nil when the values are saved.
func saveForm(r *web.Request, bp *schema.Blueprint, ec *schema.EvalContext, save func(state map[string]any) error) *web.Response {
	ec.ReceiveState(bp, ec.State)
	state := ec.State
	if bp != nil {
		allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
		if len(errs) > 0 {
			return validationErrorResponse(errs)
		}
		state = ec.Collect(allowed)
	}
	uploads, errs := schema.CommitUploads(ec, bp, state)
	if len(errs) > 0 {
		return validationErrorResponse(errs)
	}
	if err := save(state); err != nil {
		uploads.Rollback()
		return failureResponse(r, err)
	}
	uploads.Finish()
	return nil
}

func csrfToken(r *web.Request) string {
	if !r.HasSession() {
		return ""
	}
	return r.Session().Token()
}
