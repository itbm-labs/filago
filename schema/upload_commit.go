package schema

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/internal/message"
	"github.com/itbm-labs/filago/internal/report"
)

// uploadUserError is an upload failure whose text is safe to show to the user.
type uploadUserError struct {
	text   string
	params map[string]any
}

func (e uploadUserError) Error() string { return message.Format(e.text, e.params) }

// uploadErrorMessage returns the validation message for an upload failure without
// exposing internal error text.
func uploadErrorMessage(ec *EvalContext, err error) string {
	if userErr, ok := errors.AsType[uploadUserError](err); ok {
		return ec.Text(userErr.text, userErr.params)
	}
	switch {
	case errors.Is(err, ErrUploadTokenInvalid), errors.Is(err, ErrUploadOwnerMismatch):
		return ec.Text("Invalid or unauthorized file reference.")
	case errors.Is(err, ErrUploadExpired):
		return ec.Text("This upload has expired. Upload the file again.")
	case errors.Is(err, ErrUploadTooLarge):
		return ec.Text("The file is too large.")
	case errors.Is(err, ErrUploadDisallowedMIME):
		return ec.Text("This file type is not allowed.")
	default:
		report.Error(ec.Ctx, err)
		return ec.Text("The file could not be saved. Try again.")
	}
}

// CommittedUploads holds the files that CommitUploads copied to permanent storage. Call Finish
// when the save succeeds, or Rollback when it fails. The methods accept a nil receiver.
type CommittedUploads struct {
	ctx     context.Context
	stager  TempUploadStager
	ownerID string
	files   []committedFile
}

type committedFile struct{ disk, path, token string }

// Finish deletes the staged copies of the files. PruneExpired removes a copy that remains.
func (u *CommittedUploads) Finish() {
	if u == nil {
		return
	}
	for _, file := range u.files {
		if err := u.stager.DeleteTemp(u.ctx, u.ownerID, file.token); err != nil {
			report.Error(u.ctx, fmt.Errorf("filago/schema: delete staged upload: %w", err))
		}
	}
	u.files = nil
}

// Rollback deletes the permanent copies of the files when the stager is a
// CommittedUploadCleaner. The staged copies stay, so that the user can submit the form again.
func (u *CommittedUploads) Rollback() {
	if u == nil {
		return
	}
	if cleaner, ok := u.stager.(CommittedUploadCleaner); ok {
		for _, file := range u.files {
			if err := cleaner.DeleteCommitted(u.ctx, file.disk, file.path); err != nil {
				report.Error(u.ctx, fmt.Errorf("filago/schema: delete committed upload: %w", err))
			}
		}
	}
	u.files = nil
}

// CommitUploads copies the staged file of each upload token in state to its permanent
// location, and replaces the token with the path of the new file. It covers fields in layouts,
// relationships, repeaters, and builder blocks. A path that is not a token must be a path that
// ec.StoredState holds for the same field. When one file has an error, no file is copied.
func CommitUploads(ec *EvalContext, bp *Blueprint, state map[string]any) (*CommittedUploads, map[string][]string) {
	if bp == nil || state == nil {
		return nil, nil
	}
	c := &uploadCommitter{
		CommittedUploads: CommittedUploads{ctx: ec.Ctx, stager: ec.UploadStager, ownerID: ec.UserID},
		state:            state,
		errs:             make(map[string][]string),
	}
	var stored []map[string]any
	if ec.StoredState != nil {
		stored = append(stored, ec.StoredState)
	}
	c.walk(bp.Nodes(), ec.WithState(state), stored, "", "")
	if len(c.errs) > 0 {
		c.Rollback()
		return nil, c.errs
	}
	return &c.CommittedUploads, nil
}

// uploadCommitter is the state of one CommitUploads call.
type uploadCommitter struct {
	CommittedUploads
	state map[string]any
	errs  map[string][]string
}

// uploadPaths returns the trimmed file references held by an upload field value,
// which is a single string or a list of strings. The result is false for any other
// type of value.
func uploadPaths(value any) ([]string, bool) {
	switch v := value.(type) {
	case nil:
		return nil, true
	case string:
		return []string{strings.TrimSpace(v)}, true
	case []string:
		paths := make([]string, len(v))
		for i, s := range v {
			paths[i] = strings.TrimSpace(s)
		}
		return paths, true
	case []any:
		paths := make([]string, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			paths[i] = strings.TrimSpace(s)
		}
		return paths, true
	default:
		return nil, false
	}
}

// collectExistingPaths returns the file references that the saved states hold at path.
func collectExistingPaths(existing []map[string]any, path string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, state := range existing {
		value, _ := dotpath.Lookup(state, path)
		paths, _ := uploadPaths(value)
		for _, p := range paths {
			if p != "" {
				out[p] = struct{}{}
			}
		}
	}
	return out
}

// existingItemStates returns the state of each saved item of the container at path. Item
// keys are not saved, so a submitted item can use the files of any saved item.
func (f *Field) existingItemStates(ec *EvalContext, existing []map[string]any, path string) []map[string]any {
	var states []map[string]any
	for _, state := range existing {
		value, _ := dotpath.Lookup(state, path)
		if value != nil && f.formatStateFn != nil {
			value = f.formatStateFn(ec, value)
		}
		for key, item := range eachItem(value, itemAsMap) {
			states = append(states, f.itemAt(ec, path, key, item).ec.State)
		}
	}
	return states
}

// walk commits the uploads of nodes. The values are in the state of ec, and stored holds the
// saved states that the fields can keep files of.
func (c *uploadCommitter) walk(nodes []Node, ec *EvalContext, stored []map[string]any, itemPrefix, relPrefix string) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		f, isField := n.(*Field)
		if !isField {
			c.walk(n.Children(), ec, stored, itemPrefix, childPrefix(n, relPrefix))
			continue
		}

		path := prefixPathIfNeeded(relPrefix, f.Path())
		_, _, isUpload := f.UploadTarget()
		switch {
		case path == "":
		case f.isItemContainer():
			storedItems := f.existingItemStates(ec, stored, path)
			for key, item := range eachItem(ec.Get(path), itemAsMap) {
				view := f.itemAt(ec, path, key, item)
				c.walk(view.nodes, view.ec, storedItems, joinStatePath(itemPrefix, view.path), "")
			}
		case isUpload:
			c.commitField(f, ec, stored, path, joinStatePath(itemPrefix, path))
		default:
			c.walk(f.children, ec, stored, itemPrefix, relPrefix)
		}
	}
}

// commitField commits the files of one upload field, and writes their paths to the state.
func (c *uploadCommitter) commitField(f *Field, ec *EvalContext, stored []map[string]any, path, fullPath string) {
	value := ec.Get(path)
	if value == nil {
		return
	}
	tokens, ok := uploadPaths(value)
	if !ok {
		c.errs[fullPath] = append(c.errs[fullPath], ec.Text("Invalid file upload value."))
		return
	}
	if len(tokens) == 0 {
		return
	}
	storedPaths := collectExistingPaths(stored, path)
	paths := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if _, isStored := storedPaths[token]; !isStored && token != "" {
			committed, err := c.commit(f, token)
			if err != nil {
				c.errs[fullPath] = append(c.errs[fullPath], uploadErrorMessage(ec, err))
				return
			}
			token = committed
		}
		if token != "" {
			paths = append(paths, token)
		}
	}

	var final any = paths
	if _, single := value.(string); single {
		if len(paths) == 0 {
			return
		}
		final = paths[0]
	}
	ec.Set(path, final)
	if _, isFlat := c.state[fullPath]; isFlat {
		c.state[fullPath] = final
	}
}

// commit copies the staged file of token to permanent storage and returns its path.
func (c *uploadCommitter) commit(f *Field, token string) (string, error) {
	if !strings.HasPrefix(token, uploadTokenPrefix) {
		return "", ErrUploadTokenInvalid
	}
	if c.stager == nil {
		return "", uploadUserError{text: "Upload staging is not configured."}
	}
	if inspector, ok := c.stager.(UploadInspector); ok {
		meta, err := inspector.Inspect(c.ownerID, token)
		if err != nil {
			return "", err
		}
		if err := f.validateUploadMeta(meta); err != nil {
			return "", err
		}
	}
	commit := c.stager.Commit
	if preserve, _ := f.props["preserve_filenames"].(bool); preserve {
		if named, ok := c.stager.(UploadFilenameCommitter); ok {
			commit = named.CommitWithFilename
		}
	}
	disk, directory, _ := f.UploadTarget()
	path, err := commit(c.ctx, c.ownerID, token, disk, directory)
	if err != nil {
		return "", err
	}
	c.files = append(c.files, committedFile{disk: disk, path: path, token: token})
	return path, nil
}
