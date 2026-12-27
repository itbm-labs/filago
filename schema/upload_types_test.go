package schema_test

import (
	"errors"
	"path"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/itbm-labs/filago/schema"
)

func newTestStager(t *testing.T, opts ...schema.UploadStagerOption) (*schema.DiskUploadStager, *laraveltest.Client) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Config: laraveltest.Config()}, laraveltest.FakeDisk("local"))
	return schema.NewDiskUploadStager(client.Disk("local").Disk, []byte("upload-secret"), opts...), client
}

func TestUploadExtensionComesFromContent(t *testing.T) {
	stager, client := newTestStager(t)
	ctx := client.Context()

	cases := []struct{ name, mime, body, ext string }{
		{"shell.php", "text/plain", "<?php system('id');", ".txt"},
		{"page.html", "text/plain", "hello", ".txt"},
		{"notes.MD", "text/markdown", "# hi", ".md"},
		{"photo.php", "image/png", string(testPNGBytes), ".png"},
		{"data", "application/octet-stream", "\x00\x01\x02\x03", ".bin"},
	}
	for _, tc := range cases {
		token, _, err := stager.Stage(ctx, "usr_1", tc.name, tc.mime, strings.NewReader(tc.body))
		if err != nil {
			t.Errorf("Stage(%s): %v", tc.name, err)
			continue
		}
		final, err := stager.Commit(ctx, "usr_1", token, "", "files")
		if err != nil || path.Ext(final) != tc.ext {
			t.Errorf("Commit(%s) = %q, %v; want extension %s", tc.name, final, err, tc.ext)
		}
	}
}

func TestActiveUploadTypesNeedOptIn(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"></svg>`
	stager, client := newTestStager(t)
	ctx := client.Context()
	for name, tc := range map[string][2]string{
		"x.svg":  {"image/svg+xml", svg},
		"x.html": {"text/html", "<html></html>"},
	} {
		if _, _, err := stager.Stage(ctx, "usr_1", name, tc[0], strings.NewReader(tc[1])); !errors.Is(err, schema.ErrUploadDisallowedMIME) {
			t.Errorf("Stage(%s) error = %v, want ErrUploadDisallowedMIME", name, err)
		}
	}

	open, client := newTestStager(t, schema.WithAllowedMIMEs("image/svg+xml"))
	if _, meta, err := open.Stage(client.Context(), "usr_1", "x.svg", "image/svg+xml", strings.NewReader(svg)); err != nil || meta.MIME != "image/svg+xml" {
		t.Fatalf("expected an allowed SVG, got %+v, %v", meta, err)
	}
}

func TestCommittedUploadCanBeSubmittedAgainAfterFailure(t *testing.T) {
	stager, client := newTestStager(t)
	ctx := client.Context()
	disk := client.Disk("local")
	bp := schema.NewBlueprint(schema.FileUpload("file").Directory("docs").PreserveFilenames())
	token, _, err := stager.Stage(ctx, "usr_1", "Report 1.pdf", "application/pdf", strings.NewReader("%PDF-1.7"))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}

	ec := schema.NewEvalContext(ctx)
	ec.UserID = "usr_1"
	ec.UploadStager = stager
	commit := func() (string, *schema.CommittedUploads) {
		state := map[string]any{"file": token}
		committed, errs := schema.CommitUploads(ec, bp, state)
		if len(errs) > 0 {
			t.Fatalf("commit: %v", errs)
		}
		return state["file"].(string), committed
	}

	final, committed := commit()
	committed.Rollback()
	if ok, _ := disk.Exists(ctx, final); ok {
		t.Fatal("expected the committed file to be deleted")
	}

	final, committed = commit()
	committed.Finish()
	if ok, _ := disk.Exists(ctx, final); !ok || path.Base(final) != "Report 1.pdf" {
		t.Fatalf("expected %q to exist with its name", final)
	}
	if _, err := stager.Commit(ctx, "usr_1", token, "", "docs"); err == nil {
		t.Fatal("expected the staged file to be gone after the save")
	}
}

func TestSavedUploadInRepeaterItemCanBeSubmitted(t *testing.T) {
	stager, client := newTestStager(t)
	bp := schema.NewBlueprint(schema.Repeater("items", schema.FileUpload("file")))
	ec := schema.NewEvalContext(client.Context())
	ec.UserID = "usr_1"
	ec.UploadStager = stager
	ec.StoredState = map[string]any{"items": []any{map[string]any{"file": "docs/a.pdf"}}}

	state := map[string]any{"items": map[string]any{"new-key": map[string]any{"file": "docs/a.pdf"}}}
	if _, errs := schema.CommitUploads(ec, bp, state); len(errs) > 0 {
		t.Fatalf("expected the saved path to be accepted, got %v", errs)
	}
	state = map[string]any{"items": map[string]any{"new-key": map[string]any{"file": "other/b.pdf"}}}
	if _, errs := schema.CommitUploads(ec, bp, state); len(errs) == 0 {
		t.Fatal("expected an unknown path to be rejected")
	}
}
