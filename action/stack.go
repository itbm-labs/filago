package action

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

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
// arbitrarily nested mount_stacks (e.g., ["edit", "customer_id:createOption"]).
type Registry struct {
	actions map[string]*Action
}

// NewRegistry creates an immutable Action registry.
func NewRegistry(actions ...*Action) *Registry {
	reg := &Registry{actions: make(map[string]*Action, len(actions))}
	for _, a := range actions {
		if a != nil && a.Name != "" {
			reg.actions[a.Name] = a
		}
	}
	return reg
}

// Add registers an action prior to Panel.Boot() freeze.
func (r *Registry) Add(actions ...*Action) {
	for _, a := range actions {
		if a != nil && a.Name != "" {
			r.actions[a.Name] = a
		}
	}
}

// List returns a stable, name-sorted snapshot of registered actions.
func (r *Registry) List() []*Action {
	if r == nil || len(r.actions) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.actions))
	for name := range r.actions {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]*Action, 0, len(names))
	for _, name := range names {
		out = append(out, r.actions[name])
	}
	return out
}

// Resolve walks mount_stack from root action through any nested SubActions.
func (r *Registry) Resolve(stack []wire.MountFrame) (*Action, error) {
	if len(stack) == 0 {
		return nil, ErrEmptyMountStack
	}
	curr, ok := r.actions[stack[0].Action]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrActionNotFound, stack[0].Action)
	}
	for i := 1; i < len(stack); i++ {
		frame := stack[i]
		var next *Action
		if frame.ComponentPath != "" {
			next = curr.SubActions[frame.ComponentPath+":"+frame.Action]
		}
		if next == nil {
			next = curr.SubActions[frame.Action]
		}
		if next == nil {
			return nil, fmt.Errorf("%w: %s (component %q)", ErrActionNotFound, frame.Action, frame.ComponentPath)
		}
		curr = next
	}
	return curr, nil
}

// OperationName formats a mount_stack into a canonical dotted operation string (e.g., "edit.createOption").
func OperationName(stack []wire.MountFrame) string {
	names := make([]string, 0, len(stack))
	for _, f := range stack {
		names = append(names, f.Action)
	}
	return strings.Join(names, ".")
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

	if act.Visible != nil && !act.Visible(ec) {
		return MountResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}
	if act.Authorize != nil && !act.Authorize(ec) {
		return MountResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}
	if act.Disabled != nil && act.Disabled(ec) {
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
		if act.FillForm != nil {
			filled, err := act.FillForm(ec)
			if err != nil {
				return MountResult{Status: http.StatusInternalServerError, Err: err}
			}
			ec.State = schema.CloneState(filled)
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
			Modal:       act.resolvedModal(ec),
			Schema:      schemaPayload,
		},
	}
}

// SubmitOptions configures optional server-side hooks executed during action submission.
type SubmitOptions struct {
	// CommitUploads promotes staged FileUpload tokens in state to permanent storage.
	// It runs ONLY AFTER Visible, Authorize, Disabled, and schema validation succeed.
	CommitUploads func(ctx context.Context, bp *schema.Blueprint, state map[string]any) map[string][]string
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

// Submit verifies authorization, re-evaluates and validates the Action schema server-side,
// strips disallowed/hidden/disabled fields, runs bulk chunks (if configured) and Before/Run/After hooks.
func Submit(
	act *Action,
	ec *schema.EvalContext,
	req wire.ActionSubmitRequest,
) SubmitResult {
	return SubmitWithOptions(act, ec, req, SubmitOptions{})
}

// SubmitWithOptions executes an action submission with optional upload commit and
// select-all bulk key resolution hooks.
func SubmitWithOptions(
	act *Action,
	ec *schema.EvalContext,
	req wire.ActionSubmitRequest,
	opts SubmitOptions,
) SubmitResult {
	if act == nil {
		return SubmitResult{Status: http.StatusNotFound, Err: ErrActionNotFound}
	}
	if ec == nil {
		ec = schema.NewEvalContext(context.Background())
	}
	ctx := ec.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	ec.Operation = OperationName(req.MountStack)
	if rk := LastRecordKey(req.MountStack); rk != "" {
		ec.RecordKey = rk
	}
	ec.State = schema.CloneState(req.State)

	if act.Visible != nil && !act.Visible(ec) {
		return SubmitResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}
	if act.Authorize != nil && !act.Authorize(ec) {
		return SubmitResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}
	if act.Disabled != nil && act.Disabled(ec) {
		return SubmitResult{Status: http.StatusForbidden, Err: ErrActionUnauthorized}
	}

	// Re-evaluate schema visibility/disabled/dehydrated + validation rules server-side (Security Invariant #1).
	// When an action declares no Schema, sanitizedData remains empty so untrusted client keys are never smuggled in.
	sanitizedData := make(map[string]any)
	if act.Schema != nil {
		allowed, errs := schema.ValidateAndCollectDehydratable(act.Schema, ec)
		if len(errs) > 0 {
			return SubmitResult{
				Status: http.StatusUnprocessableEntity,
				Response: &wire.ActionSubmitResponse{
					WireVersion: wire.Version,
					Outcome:     wire.ActionOutcome{Type: "halt"},
					Errors:      errs,
				},
			}
		}
		for path := range allowed {
			sanitizedData[path] = ec.Get(path)
		}

		// Commit staged uploads ONLY AFTER Visible, Authorize, Disabled, and schema validation succeed.
		if opts.CommitUploads != nil {
			if uploadErrs := opts.CommitUploads(ctx, act.Schema, sanitizedData); len(uploadErrs) > 0 {
				return SubmitResult{
					Status: http.StatusUnprocessableEntity,
					Response: &wire.ActionSubmitResponse{
						WireVersion: wire.Version,
						Outcome:     wire.ActionOutcome{Type: "halt"},
						Errors:      uploadErrs,
					},
				}
			}
			for path := range allowed {
				ec.Set(path, sanitizedData[path])
			}
		}
	}

	if act.Before != nil {
		if err := act.Before(ec, sanitizedData); err != nil {
			return SubmitResult{Status: http.StatusUnprocessableEntity, Err: err}
		}
	}

	// Execute bulk record chunks when ChunkSelectedRecords is configured.
	if act.RunBulkChunk != nil {
		bulkKeys := req.BulkRecordKeys
		if req.SelectAll {
			if opts.ResolveBulkKeys != nil {
				resolved, err := opts.ResolveBulkKeys(ctx, req.TableQuery)
				if err != nil {
					return SubmitResult{Status: http.StatusUnprocessableEntity, Err: err}
				}
				bulkKeys = resolved
			} else if len(bulkKeys) == 0 {
				return SubmitResult{
					Status: http.StatusUnprocessableEntity,
					Err:    errors.New("filago/action: select_all requires ResolveBulkKeys option"),
				}
			}
		} else if len(bulkKeys) > 0 && opts.ValidateBulkKeys != nil {
			validated, err := opts.ValidateBulkKeys(ctx, bulkKeys)
			if err != nil {
				if errors.Is(err, ErrActionUnauthorized) {
					return SubmitResult{Status: http.StatusForbidden, Err: err}
				}
				return SubmitResult{Status: http.StatusUnprocessableEntity, Err: err}
			}
			bulkKeys = validated
		}
		if len(bulkKeys) > 0 {
			chunkSize := act.BulkChunkSize
			if chunkSize <= 0 {
				chunkSize = 100
			}
			for start := 0; start < len(bulkKeys); start += chunkSize {
				end := start + chunkSize
				if end > len(bulkKeys) {
					end = len(bulkKeys)
				}
				if err := act.RunBulkChunk(ec, bulkKeys[start:end], sanitizedData); err != nil {
					if errors.Is(err, ErrActionUnauthorized) {
						return SubmitResult{Status: http.StatusForbidden, Err: err}
					}
					return SubmitResult{Status: http.StatusUnprocessableEntity, Err: err}
				}
			}
		}
	}

	outcome := Close()
	if act.Run != nil {
		var err error
		outcome, err = act.Run(ec, sanitizedData)
		if err != nil {
			return SubmitResult{Status: http.StatusUnprocessableEntity, Err: err}
		}
	}

	if act.After != nil {
		if err := act.After(ec, sanitizedData); err != nil {
			return SubmitResult{Status: http.StatusInternalServerError, Err: err}
		}
	}

	return SubmitResult{
		Status: http.StatusOK,
		Response: &wire.ActionSubmitResponse{
			WireVersion: wire.Version,
			Outcome:     outcome.toWire(),
		},
	}
}
