package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func TestPlaygroundUploads(t *testing.T) {
	app, bridge := mount(t, uploadsPart)
	status := func() string { return app.Find("id:uploads-state").Text }
	dir := t.TempDir()
	for name, data := range map[string]string{
		"notes.txt": "hello", "photo.png": "png", "tool.exe": "MZ",
		"album/a.md": "# a", "album/.DS_Store": "x", "album/deep/b.txt": "b",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The picker adds checked files and lists the refused one.
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "a.pdf", Size: 10, Path: "/x/a.pdf"}, {Name: "b.zip", Size: 10, Path: "/x/b.zip"}}
	}
	app.Press("id:upload-pick")
	if !app.Exists("id:upload-a.pdf") || !strings.Contains(app.Find("id:upload-rejected").Text, "b.zip (file-type)") {
		t.Fatalf("pick: rejected %q\n%s", app.Find("id:upload-rejected").Text, app.Dump())
	}

	// A drop anywhere in the window reaches the attachments.
	app.DropFiles("id:project-name", fileURL(filepath.Join(dir, "notes.txt")), fileURL(filepath.Join(dir, "tool.exe")))
	if !app.Exists("id:upload-notes.txt") || !strings.Contains(status(), "attachments: 2 files · drop") {
		t.Fatalf("window drop: %q", status())
	}

	// The list is one Tab stop; Delete removes the focused file.
	contract.CheckPattern(t, app, contract.PatternListbox, contract.PatternOptions{
		Selector: "id:upload-list",
		Items:    ids("upload-a.pdf", "upload-notes.txt"),
	})
	app.Focus("id:upload-a.pdf")
	app.Key("delete")
	if app.Exists("id:upload-a.pdf") || !app.Find("id:upload-notes.txt").Focused {
		t.Fatal("Delete did not remove the file and focus the next")
	}

	// Pasting a copied file into the focused dropzone.
	app.ClipboardFiles = []string{fileURL(filepath.Join(dir, "photo.png"))}
	app.Focus("id:upload-zone")
	app.Key("mod+v")
	if !app.Exists("id:upload-photo.png") || !strings.Contains(status(), "paste") {
		t.Fatalf("paste: %q", status())
	}

	// A dropped folder is read through, skipping system files.
	app.DropFiles("id:folder-zone", fileURL(filepath.Join(dir, "album")))
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:folder-album/deep/b.txt") })
	if !app.Exists("id:folder-album/a.md") || app.Exists("id:folder-album/.DS_Store") {
		t.Fatalf("folder drop\n%s", app.Dump())
	}

	// Agents read the files and remove them.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Uploads > Attachments", Action: "remove", Args: []any{"photo.png"}}})
		if !res.OK {
			t.Errorf("remove: %+v", res)
		}
	})
	app.Settle()
	if app.Exists("id:upload-photo.png") || !strings.Contains(status(), "imperative · agent") {
		t.Fatalf("agent remove: %q", status())
	}
}
