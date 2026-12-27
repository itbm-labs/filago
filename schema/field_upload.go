package schema

import (
	"slices"
	"strings"

	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/wire"
)

func (f *Field) Disk(name string) *Field {
	f.props["disk"] = name
	return f
}

func (f *Field) Directory(dir string) *Field {
	f.props["directory"] = dir
	return f
}

func (f *Field) AcceptedFileTypes(mimes ...string) *Field {
	f.props["accepted_file_types"] = slices.Clone(mimes)
	return f
}

func (f *Field) MaxSizeKB(kb int64) *Field {
	f.props["max_size_kb"] = kb
	return f
}

func (f *Field) MinSizeKB(kb int64) *Field {
	f.props["min_size_kb"] = kb
	return f
}

func (f *Field) MaxFiles(n int) *Field {
	f.props["max_files"] = n
	return f
}

func (f *Field) MinFiles(n int) *Field {
	f.props["min_files"] = n
	return f
}

func (f *Field) Image(enabled ...bool) *Field {
	isImage := optional.Bool(enabled)
	f.props["image"] = isImage
	if _, set := f.props["accepted_file_types"]; isImage && !set {
		f.props["accepted_file_types"] = []string{"image/*"}
	}
	return f
}

func (f *Field) Avatar(enabled ...bool) *Field {
	f.props["avatar"] = optional.Bool(enabled)
	if optional.Bool(enabled) {
		f.Image()
	}
	return f
}

func (f *Field) ImageEditor() *Field {
	f.props["image_editor"] = true
	return f
}

func (f *Field) ImageEditorAspectRatios(ratios ...string) *Field {
	f.props["image_editor"] = true
	f.props["image_editor_aspect_ratios"] = slices.Clone(ratios)
	return f
}

func (f *Field) Downloadable(enabled ...bool) *Field {
	f.props["downloadable"] = optional.Bool(enabled)
	return f
}

func (f *Field) Openable(enabled ...bool) *Field {
	f.props["openable"] = optional.Bool(enabled)
	return f
}

func (f *Field) Previewable(enabled ...bool) *Field {
	f.props["previewable"] = optional.Bool(enabled)
	return f
}

// PreserveFilenames keeps the file name of the user. Each file goes in its own directory, so
// that two files with the same name do not overwrite each other.
func (f *Field) PreserveFilenames(enabled ...bool) *Field {
	f.props["preserve_filenames"] = optional.Bool(enabled)
	return f
}

// UploadTarget reports the destination disk/directory configured for a
// FileUpload field. It returns ok=false for non-upload fields.
func (f *Field) UploadTarget() (disk string, directory string, ok bool) {
	if f.kind != "file_upload" {
		return "", "", false
	}
	disk, _ = f.props["disk"].(string)
	directory, _ = f.props["directory"].(string)
	return disk, directory, true
}

// UploadMultiple reports whether this upload field accepts multiple files.
func (f *Field) UploadMultiple() bool {
	multiple, _ := f.props["multiple"].(bool)
	return multiple
}

func (f *Field) validateUploadValue(ec *EvalContext, label string, value any) []string {
	if isEmptyValue(value) {
		return nil
	}
	paths, _ := uploadPaths(value)
	tokens := slices.DeleteFunc(paths, func(path string) bool { return path == "" })

	var errs []string
	if minFiles, ok := f.props["min_files"].(int); ok && minFiles > 0 && len(tokens) < minFiles {
		errs = append(errs, ec.invalid("validation.min.files", "The :attribute field must have at least :min files.", label, map[string]any{"min": minFiles}))
	}
	if maxFiles, ok := f.props["max_files"].(int); ok && maxFiles > 0 && len(tokens) > maxFiles {
		errs = append(errs, ec.invalid("validation.max.files", "The :attribute field must not have more than :max files.", label, map[string]any{"max": maxFiles}))
	}

	inspector, ok := ec.UploadStager.(UploadInspector)
	if !ok {
		return errs
	}
	for _, token := range tokens {
		if !strings.HasPrefix(token, uploadTokenPrefix) {
			continue
		}
		meta, err := inspector.Inspect(ec.UserID, token)
		if err == nil {
			err = f.validateUploadMeta(meta)
		}
		if err != nil {
			errs = append(errs, uploadErrorMessage(ec, err))
		}
	}
	return errs
}

func (f *Field) validateUploadMeta(meta wire.FileMeta) error {
	if accepted, ok := f.props["accepted_file_types"].([]string); ok && len(accepted) > 0 {
		if !mimeMatchesList(meta.MIME, meta.Name, accepted) {
			return ErrUploadDisallowedMIME
		}
	}
	if maxKB, ok := f.props["max_size_kb"].(int64); ok && maxKB > 0 && meta.SizeBytes > maxKB*1024 {
		return uploadUserError{"The file must not be larger than :max KB.", map[string]any{"max": maxKB}}
	}
	if minKB, ok := f.props["min_size_kb"].(int64); ok && minKB > 0 && meta.SizeBytes < minKB*1024 {
		return uploadUserError{"The file must be at least :min KB.", map[string]any{"min": minKB}}
	}
	return nil
}
