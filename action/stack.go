package action

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

var (
	// ErrActionNotFound indicates the mount_stack did not resolve to a registered Action.
	ErrActionNotFound = errors.New("filago/action: action not found")
	// ErrActionUnauthorized indicates the Action.Authorize hook denied execution.
	ErrActionUnauthorized = errors.New("filago/action: unauthorized action")
	// ErrEmptyMountStack indicates a mount or submit request provided no mount_stack frames.
	ErrEmptyMountStack = errors.New("filago/action: empty mount stack")
)

// Registry maps top-level action names to immutable *Action definitions and resolves
// the stacks of nested actions that the client opens.
type Registry struct {
	actions map[string]*Action
	keys    []string // In the order of registration
}

// NewRegistry creates an immutable Action registry.
func NewRegistry(actions ...*Action) *Registry {
	reg := &Registry{actions: make(map[string]*Action, len(actions))}
	reg.Add(actions...)
	return reg
}

// Add registers actions by their names. An action replaces the registered action with the same
// name, and keeps its position. Call Add only before Panel.Boot.
func (r *Registry) Add(actions ...*Action) {
	for _, a := range actions {
		if a != nil {
			r.AddAs(a.Name, a)
		}
	}
}

// AddMissing registers the actions whose names are not registered. Call it only before
// Panel.Boot.
func (r *Registry) AddMissing(actions ...*Action) {
	for _, a := range actions {
		if a != nil && r.actions[a.Name] == nil {
			r.AddAs(a.Name, a)
		}
	}
}

// AddAs registers an action by key, which is its name, or "componentPath:name" for the action
// of a form field. Call it only before Panel.Boot.
func (r *Registry) AddAs(key string, a *Action) {
	if a == nil || key == "" {
		return
	}
	if r.actions[key] == nil {
		r.keys = append(r.keys, key)
	}
	r.actions[key] = a
}

// List returns the actions in the order of registration.
func (r *Registry) List() []*Action {
	out := make([]*Action, 0, len(r.keys))
	for _, key := range r.keys {
		out = append(out, r.actions[key])
	}
	return out
}

// All returns the registered actions by their keys.
func (r *Registry) All() iter.Seq2[string, *Action] { return maps.All(r.actions) }

// Descriptors returns the descriptors of the actions that include accepts and that the user
// can see, in the order of registration. An action that has nothing to run, open, or link to is left out.
func (r *Registry) Descriptors(ec *schema.EvalContext, include func(*Action) bool) []wire.ActionDescriptor {
	var out []wire.ActionDescriptor
	for _, a := range r.List() {
		hasEffect := a.OpensModal() || a.Run != nil || a.RunBulkChunk != nil || a.URL != nil
		if !hasEffect || !include(a) {
			continue
		}
		if desc, ok := a.Descriptor(ec); ok {
			out = append(out, desc)
		}
	}
	return out
}

// Resolve walks mount_stack from root action through any nested SubActions.
func (r *Registry) Resolve(stack []wire.MountFrame) (*Action, error) {
	if len(stack) == 0 {
		return nil, ErrEmptyMountStack
	}
	actions := r.actions
	var found *Action
	for _, frame := range stack {
		if found = findAction(actions, frame); found == nil {
			return nil, fmt.Errorf("%w: %s", ErrActionNotFound, frameName(frame))
		}
		actions = found.SubActions
	}
	return found, nil
}

// findAction returns the action for frame. An action that is registered for the component
// has precedence over one that is registered for any component.
func findAction(actions map[string]*Action, frame wire.MountFrame) *Action {
	if frame.ComponentPath != "" {
		if a := actions[frame.ComponentPath+":"+frame.Action]; a != nil {
			return a
		}
	}
	return actions[frame.Action]
}

// Allowed reports whether the action is visible, authorized, and not disabled for ec.
func (a *Action) Allowed(ec *schema.EvalContext) bool {
	return (a.Visible == nil || a.Visible(ec)) &&
		(a.Authorize == nil || a.Authorize(ec)) &&
		(a.Disabled == nil || !a.Disabled(ec))
}

// OperationName returns the name for a stack of open actions, for example
// "edit/createOption@customer_id" for the createOption action of the customer_id field in the
// edit modal. ParseOperation is the inverse function.
func OperationName(stack []wire.MountFrame) string {
	names := make([]string, len(stack))
	for i, frame := range stack {
		names[i] = frameName(frame)
	}
	return strings.Join(names, "/")
}

// ParseOperation returns the action stack for a name that OperationName made. Each frame gets
// recordKey as its record.
func ParseOperation(operation, recordKey string) []wire.MountFrame {
	names := strings.Split(operation, "/")
	stack := make([]wire.MountFrame, len(names))
	for i, name := range names {
		action, component, _ := strings.Cut(name, "@")
		stack[i] = wire.MountFrame{Action: action, ComponentPath: component, RecordKey: recordKey}
	}
	return stack
}

func frameName(frame wire.MountFrame) string {
	if frame.ComponentPath == "" {
		return frame.Action
	}
	return frame.Action + "@" + frame.ComponentPath
}

// LastRecordKey returns the nearest non-empty record_key walking backwards through mount_stack.
func LastRecordKey(stack []wire.MountFrame) string {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].RecordKey != "" {
			return stack[i].RecordKey
		}
	}
	return ""
}

// MountResult holds the HTTP status and response payload for POST /{panel}/_action/mount.
type MountResult struct {
	Status   int
	Response *wire.ActionMountResponse
	Err      error
}

// Mount lazily hydrates an Action modal, verifying Authorize and issuing a signed action_token.
func Mount(
	act *Action,
	ec *schema.EvalContext,
	signer security.ContextSigner,
	baseClaims security.ContextClaims,
	stack []wire.MountFrame,
) MountResult {
	if act == nil {
		return MountResult{Status: http.StatusNotFound, Err: ErrActionNotFound}
	}

	op := OperationName(stack)
	ec.Operation = op
	if rk := LastRecordKey(stack); rk != "" {
		ec.RecordKey = rk
	}

	ec.ReadOnly = act.ReadOnly
	if !act.Allowed(ec) {
		return MountResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}

	actionClaims := baseClaims
	actionClaims.Operation = op
	actionClaims.RecordKey = ec.RecordKey
	actionClaims.ExpiresAt = 0 // Use signer default TTL.

	actionToken, err := signer.Sign(actionClaims)
	if err != nil {
		return MountResult{Status: http.StatusInternalServerError, Err: err}
	}

	var schemaPayload *wire.SchemaPayload
	if act.Schema != nil {
		if ec.State, err = act.InitialState(ec); err != nil {
			return MountResult{Status: http.StatusInternalServerError, Err: err}
		}
		evaluated, err := schema.Evaluate(act.Schema, ec, actionToken, 1)
		if err != nil {
			return MountResult{Status: http.StatusInternalServerError, Err: err}
		}
		schemaPayload = &evaluated
	}

	return MountResult{
		Status: http.StatusOK,
		Response: &wire.ActionMountResponse{
			WireVersion: wire.Version,
			Operation:   op,
			ActionToken: actionToken,
			OpensModal:  act.OpensModal(),
			Modal:       act.resolvedModal(ec),
			Schema:      schemaPayload,
		},
	}
}

// SubmitOptions configures optional server-side hooks executed during action submission.
type SubmitOptions struct {
	// ResolveBulkKeys resolves all matching record keys across all pages when
	// ActionSubmitRequest.SelectAll is true.
	ResolveBulkKeys func(ctx context.Context, query *wire.TableQueryState) ([]string, error)
	// ValidateBulkKeys filters/verifies client-supplied BulkRecordKeys against tenant,
	// parent, and authorization scopes before passing them to RunBulkChunk.
	ValidateBulkKeys func(ctx context.Context, keys []string) ([]string, error)
}

// SubmitResult holds the HTTP status and response payload for POST /{panel}/_action/submit.
type SubmitResult struct {
	Status   int
	Response *wire.ActionSubmitResponse
	Err      error
}

// Halted reports whether the action stopped without completing and left its modal open.
func (r SubmitResult) Halted() bool {
	return r.Response != nil && r.Response.Outcome.Type == "halt"
}

// failedSubmit returns the result for an error from a hook of the action. A web.Errorf error
// keeps its status, and any other error is a server error.
func failedSubmit(err error) SubmitResult {
	status := web.StatusOf(err)
	if errors.Is(err, ErrActionUnauthorized) {
		status = http.StatusForbidden
	}
	return SubmitResult{Status: status, Err: err}
}

// Submit checks the authorization and the form of the action again, runs it, and moves the
// uploaded files of the form to permanent storage. Values of fields that are hidden, disabled,
// or unknown do not reach the action.
func Submit(
	act *Action,
	ec *schema.EvalContext,
	req wire.ActionSubmitRequest,
) SubmitResult {
	return SubmitWithOptions(act, ec, req, SubmitOptions{})
}

// SubmitWithOptions is Submit for an action of a table, whose options find the records of a
// bulk action.
func SubmitWithOptions(
	act *Action,
	ec *schema.EvalContext,
	req wire.ActionSubmitRequest,
	opts SubmitOptions,
) SubmitResult {
	if act == nil {
		return SubmitResult{Status: http.StatusNotFound, Err: ErrActionNotFound}
	}
	ec.Operation = OperationName(req.MountStack)
	if rk := LastRecordKey(req.MountStack); rk != "" {
		ec.RecordKey = rk
	}
	ec.ReadOnly = act.ReadOnly
	if !act.Allowed(ec) {
		return SubmitResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}
	if act.Schema != nil {
		var err error
		if ec.StoredState, err = act.InitialState(ec); err != nil {
			return failedSubmit(err)
		}
	}
	ec.ReceiveState(act.Schema, req.State)

	// An action without a form gets no data, because nothing validates the state of the client.
	data := make(map[string]any)
	if act.Schema != nil {
		allowed, errs := schema.ValidateAndCollectDehydratable(act.Schema, ec)
		if len(errs) > 0 {
			return rejectedForm(errs)
		}
		data = ec.Collect(allowed)
	}
	uploads, errs := schema.CommitUploads(ec, act.Schema, data)
	if len(errs) > 0 {
		return rejectedForm(errs)
	}
	for path, value := range data {
		ec.Set(path, value)
	}

	outcome, err := execute(act, ec, req, data, opts)
	if err != nil {
		uploads.Rollback()
		return failedSubmit(err)
	}
	result := SubmitResult{
		Status: http.StatusOK,
		Response: &wire.ActionSubmitResponse{
			WireVersion: wire.Version,
			Outcome:     outcome.toWire(ec),
		},
	}
	if result.Halted() {
		// The modal stays open, so the user can submit the same files again.
		uploads.Rollback()
	} else {
		uploads.Finish()
	}
	return result
}

// rejectedForm returns the errors of the form and keeps the modal open.
func rejectedForm(errs map[string][]string) SubmitResult {
	return SubmitResult{
		Status: http.StatusUnprocessableEntity,
		Response: &wire.ActionSubmitResponse{
			WireVersion: wire.Version,
			Outcome:     wire.ActionOutcome{Type: "halt"},
			Errors:      errs,
		},
	}
}

// execute runs the hooks of the action, and its bulk function for the selected records.
func execute(act *Action, ec *schema.EvalContext, req wire.ActionSubmitRequest, data map[string]any, opts SubmitOptions) (Outcome, error) {
	if act.Before != nil {
		if err := act.Before(ec, data); err != nil {
			return Outcome{}, err
		}
	}
	if act.RunBulkChunk != nil {
		keys, err := selectedKeys(ec, req, opts)
		if err != nil {
			return Outcome{}, err
		}
		for chunk := range slices.Chunk(keys, cmp.Or(max(act.BulkChunkSize, 0), defaultBulkChunkSize)) {
			if err := act.RunBulkChunk(ec, chunk, data); err != nil {
				return Outcome{}, err
			}
		}
	}
	outcome := Close()
	if act.Run != nil {
		var err error
		if outcome, err = act.Run(ec, data); err != nil {
			return Outcome{}, err
		}
	}
	if act.After != nil {
		if err := act.After(ec, data); err != nil {
			return Outcome{}, err
		}
	}
	return outcome, nil
}

// selectedKeys returns the keys of the records that the user selected for a bulk action.
func selectedKeys(ec *schema.EvalContext, req wire.ActionSubmitRequest, opts SubmitOptions) ([]string, error) {
	keys := req.BulkRecordKeys
	var err error
	switch {
	case req.SelectAll && opts.ResolveBulkKeys != nil:
		keys, err = opts.ResolveBulkKeys(ec.Ctx, req.TableQuery)
	case req.SelectAll:
		return nil, errors.New("filago/action: select_all requires the ResolveBulkKeys option")
	case len(keys) > 0 && opts.ValidateBulkKeys != nil:
		keys, err = opts.ValidateBulkKeys(ec.Ctx, keys)
	}
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, web.Errorf(http.StatusUnprocessableEntity, "%s", ec.Text("Select at least one record."))
	}
	return keys, nil
}
