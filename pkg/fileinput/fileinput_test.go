package fileinput_test

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

// parts are a Trigger, a pasting Dropzone and a List of Items with remove
// buttons, each file's test IDs named after its relative path.
func parts() []core.Node {
	return []core.Node{
		fileinput.Trigger{View: core.View{TestID: "trigger", Children: text("Choose")}},
		fileinput.Dropzone{Paste: true, View: core.View{TestID: "zone", Label: "Drop files", Class: "data-rejected:opacity-50", Children: text("Drop here")}},
		fileinput.List{View: core.View{TestID: "list"}, Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
			name := fileinput.RelativePath(file())
			return fileinput.Item{View: core.View{TestID: "item-" + name, Children: []core.Node{
				core.Text{ContentFunc: func() string { return fileinput.RelativePath(file()) }},
				fileinput.ItemRemove{View: core.View{TestID: "rm-" + name, Label: "Remove " + name, Children: text("x")}},
			}}}
		}},
	}
}

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	value   *core.Signal[[]fileinput.File]
	changes []string
	rejects []string
}

// start mounts r, controlled by the harness, which records each change as
// "reason/source" and each rejection as "name:reason,...".
func start(t *testing.T, r fileinput.Root, opts ...nsgotest.Option) *harness {
	t.Helper()
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.value = core.NewSignalFunc(cx, r.DefaultValue, func(a, b []fileinput.File) bool { return false })
		r.Value = h.value.Get
		r.OnValueChange = func(v []fileinput.File, d *primitive.Details) {
			h.changes = append(h.changes, d.Reason.String()+"/"+d.Source.String())
			h.value.Set(v)
		}
		r.OnReject = func(rs []fileinput.Rejection, d *primitive.Details) {
			for _, x := range rs {
				var why []string
				for _, w := range x.Reasons {
					why = append(why, string(w))
				}
				h.rejects = append(h.rejects, fileinput.RelativePath(x.File)+":"+strings.Join(why, ","))
			}
		}
		if r.View.Label == "" {
			r.View.Label = "Attachments"
		}
		if r.View.Children == nil {
			r.View.Children = parts()
		}
		return r
	}, append([]nsgotest.Option{contract.Desktop}, opts...)...)
	return h
}

func (h *harness) names() []string {
	var out []string
	h.app.Post(func() {
		for _, f := range h.value.GetUntracked() {
			out = append(out, fileinput.RelativePath(f))
		}
	})
	h.app.Settle()
	return out
}

func (h *harness) want(t *testing.T, want ...string) {
	t.Helper()
	got := h.names()
	if !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
		t.Fatalf("files %q, want %q", got, want)
	}
	for _, n := range want {
		if !h.app.Exists("id:item-" + n) {
			t.Fatalf("file %q not rendered\n%s", n, h.app.Dump())
		}
	}
}

// act runs one agent step on the input and reports whether it succeeded.
func (h *harness) act(action string, args ...any) bool {
	var res agent.ActResult
	h.app.Post(func() {
		res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Attachments", Action: action, Args: args}})
	})
	h.app.Settle()
	return res.OK
}

// pressed reports whether the last change was for reason from a pointer:
// the headless model presses with a mouse or a finger.
func (h *harness) pressed(reason string) bool {
	r, src, _ := strings.Cut(h.lastChange(), "/")
	return r == reason && (src == "mouse" || src == "touch")
}

func (h *harness) lastChange() string {
	if len(h.changes) == 0 {
		return ""
	}
	return h.changes[len(h.changes)-1]
}

// file returns a picked core.File named name of size bytes, written into a
// folder of the test's own so that no file on the host takes its place.
func file(t *testing.T, name string, size int64) core.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(strings.Repeat("x", int(size))), 0o644); err != nil {
		t.Fatal(err)
	}
	return core.File{Name: name, Size: size, Path: p}
}

// disk writes files of the given sizes into a new folder and returns it.
func disk(t *testing.T, files map[string]int) string {
	t.Helper()
	dir := t.TempDir()
	for name, size := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func TestPickerAddsCheckedFiles(t *testing.T) {
	h := start(t, fileinput.Root{
		Multiple: true,
		Accept:   []string{"image/*", ".pdf"},
		MaxSize:  100,
		MinSize:  2,
		MaxFiles: 3,
		Validate: func(f fileinput.File, files []fileinput.File) fileinput.RejectReason {
			if strings.HasPrefix(f.Name, "secret") {
				return "secret-name"
			}
			return ""
		},
		Picker: core.PickFilesOptions{Title: "Attach"},
	})
	picked := []core.File{
		file(t, "a.png", 10),
		file(t, "doc.pdf", 50),
		file(t, "notes.txt", 10),
		file(t, "huge.png", 500),
		file(t, "tiny.jpg", 1),
		file(t, "secret.png", 10),
		file(t, "b.png", 10),
		file(t, "c.png", 10),
	}
	h.app.PickFiles = func(nsgotest.FilePick) []core.File { return picked }
	h.app.Press("id:trigger")
	if len(h.app.FilePicks) != 1 {
		t.Fatalf("picks %d, want 1", len(h.app.FilePicks))
	}
	pick := h.app.FilePicks[0]
	if pick.Limit < 8 || pick.Title != "Attach" || !slices.Equal(pick.Types, []string{"image/*", ".pdf"}) {
		t.Fatalf("pick %+v did not carry Accept, MaxFiles and the hints", pick)
	}
	h.want(t, "a.png", "doc.pdf", "b.png")
	if !h.pressed("picker") || len(h.changes) != 1 {
		t.Fatalf("changes %q, want one picker change from a pointer", h.changes)
	}
	want := []string{
		"notes.txt:file-type", "huge.png:file-too-large", "tiny.jpg:file-too-small",
		"secret.png:secret-name", "c.png:too-many-files",
	}
	if !slices.Equal(h.rejects, want) {
		t.Fatalf("rejects %q, want %q", h.rejects, want)
	}
	if got := h.app.Announced; len(got) == 0 || got[len(got)-1] != "Added 3 files. Rejected 5 files" {
		t.Fatalf("announced %q", got)
	}
	if h.app.Find("id:zone").Style.Opacity != 0.5 {
		t.Fatal("zone does not show the rejected state")
	}
	// Full: another pick refuses everything as too many.
	h.rejects = nil
	more := file(t, "d.png", 10)
	h.app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{more} }
	h.app.Press("id:trigger")
	h.want(t, "a.png", "doc.pdf", "b.png")
	if !slices.Equal(h.rejects, []string{"d.png:too-many-files"}) {
		t.Fatalf("rejects %q", h.rejects)
	}
	// A picker the user cancels changes nothing.
	h.app.PickFiles = nil
	h.app.Press("id:trigger")
	if len(h.changes) != 1 {
		t.Fatalf("a canceled pick changed the files: %q", h.changes)
	}
}

// A picked file is checked with the size and type the platform reported:
// the input does not read its path again.
func TestPickerTrustsReportedSizeAndType(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, Accept: []string{"image/*"}, MaxSize: 100})
	gone := t.TempDir()
	picked := []core.File{
		{Name: "scan", MIME: "image/png", Size: 10, Path: filepath.Join(gone, "scan")},
		{Name: "big.png", Size: 500, Path: filepath.Join(gone, "big.png")},
	}
	h.app.PickFiles = func(nsgotest.FilePick) []core.File { return picked }
	h.app.Press("id:trigger")
	h.want(t, "scan")
	if !slices.Equal(h.rejects, []string{"big.png:file-too-large"}) {
		t.Fatalf("rejects %q", h.rejects)
	}
}

func TestSingleFileReplaces(t *testing.T) {
	h := start(t, fileinput.Root{})
	picked := file(t, "a.txt", 1)
	h.app.PickFiles = func(p nsgotest.FilePick) []core.File {
		if p.Limit != 1 {
			t.Errorf("single pick limit %d", p.Limit)
		}
		return []core.File{picked}
	}
	h.app.Press("id:trigger")
	h.want(t, "a.txt")
	dir := disk(t, map[string]int{"b.txt": 2, "c.txt": 3})
	h.app.DropFiles("id:zone", fileURL(filepath.Join(dir, "b.txt")), fileURL(filepath.Join(dir, "c.txt")))
	h.want(t, "b.txt")
	if !slices.Equal(h.rejects, []string{"c.txt:too-many-files"}) {
		t.Fatalf("rejects %q", h.rejects)
	}
	if h.lastChange() != "drop/mouse" {
		t.Fatalf("changes %q", h.changes)
	}
	if got := h.app.Announced[len(h.app.Announced)-1]; got != "Added b.txt. Removed a.txt. Rejected c.txt" {
		t.Fatalf("announced %q", got)
	}
}

func TestDropReadsFolders(t *testing.T) {
	dir := disk(t, map[string]int{
		"album/a.jpg":            3,
		"album/.DS_Store":        5,
		"album/._a.jpg":          5,
		"album/nested/b.png":     4,
		"album/__MACOSX/c.png":   4,
		"album/nested/Thumbs.db": 1,
		"loose.txt":              2,
	})
	h := start(t, fileinput.Root{Multiple: true, Directory: true})
	h.app.DropFiles("id:zone", fileURL(filepath.Join(dir, "album")), fileURL(filepath.Join(dir, "loose.txt")))
	h.app.WaitUntil(5*time.Second, func() bool { return len(h.changes) > 0 })
	h.want(t, "loose.txt", "album/a.jpg", "album/nested/b.png")
	if h.lastChange() != "drop/mouse" {
		t.Fatalf("changes %q", h.changes)
	}
	var paths []string
	h.app.Post(func() {
		for _, f := range h.value.GetUntracked() {
			paths = append(paths, f.Path)
			if f.Size == 0 || f.MIME == "" {
				t.Errorf("%s lost its size or type: %+v", f.Name, f)
			}
		}
	})
	h.app.Settle()
	if paths[2] != filepath.Join(dir, "album", "nested", "b.png") {
		t.Fatalf("paths %q", paths)
	}
	// Dropping the same files again adds nothing.
	h.app.DropFiles("id:zone", fileURL(filepath.Join(dir, "loose.txt")))
	if len(h.changes) != 1 {
		t.Fatalf("a dropped duplicate changed the files: %q", h.changes)
	}
}

func TestDropRefusesFoldersWithoutDirectory(t *testing.T) {
	dir := disk(t, map[string]int{"album/a.jpg": 3, "b.txt": 1})
	h := start(t, fileinput.Root{Multiple: true})
	h.app.DropFiles("id:zone", fileURL(filepath.Join(dir, "album")), fileURL(filepath.Join(dir, "b.txt")))
	h.want(t, "b.txt")
	if !slices.Equal(h.rejects, []string{"album:file-type"}) {
		t.Fatalf("rejects %q", h.rejects)
	}
	if got := h.app.Announced[len(h.app.Announced)-1]; got != "Added b.txt. Rejected album" {
		t.Fatalf("announced %q", got)
	}
	// A folder alone is refused too, rather than dropped unheard.
	h.app.DropFiles("id:zone", fileURL(filepath.Join(dir, "album")))
	if len(h.rejects) != 2 || h.app.Announced[len(h.app.Announced)-1] != "Rejected album" {
		t.Fatalf("rejects %q, announced %q", h.rejects, h.app.Announced)
	}
}

func TestClickFocusesPasteZone(t *testing.T) {
	dir := disk(t, map[string]int{"p.txt": 4})
	h := start(t, fileinput.Root{Multiple: true})
	h.app.MouseDown("id:zone", core.MouseButtonLeft)
	h.app.MouseUp("id:zone", core.MouseButtonLeft)
	if !h.app.Find("id:zone").Focused {
		t.Fatalf("a click left the paste zone unfocused\n%s", h.app.Dump())
	}
	h.app.ClipboardFiles = []string{fileURL(filepath.Join(dir, "p.txt"))}
	h.app.Key("mod+v")
	h.want(t, "p.txt")
}

func TestPickDirectory(t *testing.T) {
	dir := disk(t, map[string]int{"x/1.txt": 1, "x/2.txt": 2, "x/desktop.ini": 1})
	h := start(t, fileinput.Root{Multiple: true, Directory: true})
	h.app.PickDirectories = func(p nsgotest.DirectoryPick) []core.Directory {
		if p.Limit < 2 {
			t.Errorf("multiple folder pick limit %d", p.Limit)
		}
		return []core.Directory{{Name: "x", Path: filepath.Join(dir, "x")}}
	}
	h.app.Press("id:trigger")
	h.app.WaitUntil(5*time.Second, func() bool { return len(h.changes) > 0 })
	h.want(t, "x/1.txt", "x/2.txt")
	if !h.pressed("picker") || len(h.app.FilePicks) != 0 {
		t.Fatalf("changes %q, file picks %d", h.changes, len(h.app.FilePicks))
	}
}

func TestPasteFilesAndImage(t *testing.T) {
	dir := disk(t, map[string]int{"p.txt": 4})
	h := start(t, fileinput.Root{Multiple: true})
	h.app.ClipboardFiles = []string{fileURL(filepath.Join(dir, "p.txt"))}
	h.app.Focus("id:zone")
	h.app.Key("mod+v")
	h.want(t, "p.txt")
	if h.lastChange() != "paste/keyboard" {
		t.Fatalf("changes %q", h.changes)
	}
	h.app.ClipboardFiles = nil
	h.app.ClipboardImage = pngBytes(t)
	h.app.Key("mod+v")
	h.want(t, "p.txt", "image.png")
	var img fileinput.File
	h.app.Post(func() { img = h.value.GetUntracked()[1] })
	h.app.Settle()
	if img.MIME != "image/png" || img.Size != int64(len(h.app.ClipboardImage)) {
		t.Fatalf("pasted image %+v", img)
	}
	rc, err := img.Open()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if len(data) != int(img.Size) {
		t.Fatalf("read %d bytes of the pasted image, want %d", len(data), img.Size)
	}
}

func TestCameraCapture(t *testing.T) {
	var h *harness
	h = start(t, fileinput.Root{View: core.View{Children: []core.Node{
		fileinput.Trigger{Capture: true, Photo: core.PhotoOptions{MaxDimension: 800}, View: core.View{TestID: "camera", Children: text("Take photo")}},
	}}}, nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone, Camera: true}))
	h.app.TakePhoto = func(p nsgotest.ImagePick) (*core.PickedFile, error) {
		if p.MaxDimension != 800 {
			t.Errorf("photo pick %+v lost MaxDimension", p)
		}
		return &core.PickedFile{Name: "IMG_1.jpg", MIME: "image/jpeg", Data: []byte("jpeg")}, nil
	}
	h.app.Press("id:camera")
	if got := h.names(); !slices.Equal(got, []string{"IMG_1.jpg"}) {
		t.Fatalf("files %q", got)
	}
	if !strings.HasPrefix(h.lastChange(), "picker/") || len(h.app.Photos) != 1 {
		t.Fatalf("changes %q photos %d", h.changes, len(h.app.Photos))
	}
}

func TestCaptureFallsBackToPicker(t *testing.T) {
	h := start(t, fileinput.Root{View: core.View{Children: []core.Node{
		fileinput.Trigger{Capture: true, View: core.View{TestID: "camera", Children: text("Take photo")}},
	}}})
	picked := file(t, "a.jpg", 1)
	h.app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{picked} }
	h.app.Press("id:camera")
	if len(h.app.Photos) != 0 || len(h.app.FilePicks) != 1 {
		t.Fatalf("photos %d picks %d: no camera must open the picker", len(h.app.Photos), len(h.app.FilePicks))
	}
}

func many(t *testing.T) []fileinput.File {
	return []fileinput.File{{File: file(t, "a.txt", 1)}, {File: file(t, "b.txt", 2)}, {File: file(t, "c.txt", 3)}}
}

func TestListKeyboard(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t)})
	contract.CheckPattern(t, h.app, contract.PatternListbox, contract.PatternOptions{
		Selector: "id:list",
		Items:    []string{"id:item-a.txt", "id:item-b.txt", "id:item-c.txt"},
	})
	h.app.Focus("id:item-a.txt")
	h.app.Key("down")
	h.app.Key("delete")
	h.want(t, "a.txt", "c.txt")
	if h.lastChange() != "keyboard/keyboard" {
		t.Fatalf("changes %q", h.changes)
	}
	if !h.app.Find("id:item-c.txt").Focused {
		t.Fatalf("focus did not go to the next file\n%s", h.app.Dump())
	}
	if got := h.app.Announced[len(h.app.Announced)-1]; got != "Removed b.txt" {
		t.Fatalf("announced %q", got)
	}
	h.app.Key("backspace")
	h.want(t, "a.txt")
	if !h.app.Find("id:item-a.txt").Focused {
		t.Fatal("removing the last file did not focus the one before")
	}
	h.app.Key("delete")
	h.want(t)
	if !h.app.Find("id:trigger").Focused {
		t.Fatal("emptying the list did not focus the trigger")
	}
}

func TestListIsOneTabStop(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t)})
	stops := 0
	for _, id := range []string{"a.txt", "b.txt", "c.txt"} {
		if v := h.app.Find("id:item-" + id); v.Props.Focusable {
			stops++
		}
		if h.app.Find("id:rm-" + id).Props.Focusable {
			t.Fatalf("remove button of %s is a Tab stop", id)
		}
	}
	if stops != 1 {
		t.Fatalf("%d Tab stops in the list, want 1", stops)
	}
}

func TestHorizontalListRTL(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t), View: core.View{Children: []core.Node{
		fileinput.List{Horizontal: true, View: core.View{TestID: "list", Style: core.Style{Direction: core.Row}}, Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
			name := file().Name
			return fileinput.Item{View: core.View{TestID: "item-" + name, Style: core.Style{Width: core.Pt(40)}, Children: text(name)}}
		}},
	}}})
	contract.CheckRTL(t, h.app, contract.PatternOptions{Items: []string{"id:item-a.txt", "id:item-b.txt", "id:item-c.txt"}})
}

func TestItemRemove(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t)})
	h.app.Press("id:rm-b.txt")
	h.want(t, "a.txt", "c.txt")
	if !h.pressed("removePress") {
		t.Fatalf("changes %q", h.changes)
	}
	h.app.Touch("id:rm-a.txt", core.Point{X: 2, Y: 2}).Lift()
	h.want(t, "c.txt")
	if h.lastChange() != "removePress/touch" {
		t.Fatalf("changes %q", h.changes)
	}
}

func TestCanceledChangeKeepsFiles(t *testing.T) {
	var app *nsgotest.App
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return fileinput.Root{
			Multiple:     true,
			DefaultValue: many(t),
			View:         core.View{Label: "Files", Children: parts()},
			OnValueChange: func(v []fileinput.File, d *primitive.Details) {
				if d.Reason == fileinput.ReasonRemovePress {
					d.Cancel()
				}
			},
		}
	}, contract.Desktop)
	app.Press("id:rm-a.txt")
	if !app.Exists("id:item-a.txt") {
		t.Fatal("a canceled removal removed the file")
	}
	// Uncontrolled: Delete still removes.
	app.Focus("id:item-a.txt")
	app.Key("delete")
	if app.Exists("id:item-a.txt") {
		t.Fatal("Delete did not remove the file of an uncontrolled input")
	}
}

func TestReadOnlyAndDisabled(t *testing.T) {
	ro := true
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t), ReadOnly: func() bool { return ro }})
	picked := file(t, "d.txt", 1)
	h.app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{picked} }
	h.app.Press("id:trigger")
	if !h.app.Find("id:rm-a.txt").Props.Disabled {
		t.Fatal("a remove button of a read-only input is enabled")
	}
	h.app.Focus("id:item-a.txt")
	h.app.Key("delete")
	h.want(t, "a.txt", "b.txt", "c.txt")
	if len(h.app.FilePicks) != 0 || len(h.changes) != 0 {
		t.Fatalf("a read-only input picked %d times and changed %q", len(h.app.FilePicks), h.changes)
	}
	if h.act("clear") {
		t.Fatal("an agent cleared a read-only input")
	}

	d := start(t, fileinput.Root{View: core.View{Disabled: func() bool { return true }}})
	if !d.app.Find("id:trigger").Props.Disabled || !d.app.Find("id:zone").Props.Disabled {
		t.Fatal("parts of a disabled input are enabled")
	}
}

func TestController(t *testing.T) {
	ctl := fileinput.NewController()
	if err := ctl.Add(fileinput.File{File: file(t, "x.txt", 1)}); err != primitive.ErrNotMounted {
		t.Fatalf("Add before mounting: %v", err)
	}
	h := start(t, fileinput.Root{Multiple: true, Controller: ctl, Accept: []string{".txt"}})
	x, y := fileinput.File{File: file(t, "x.txt", 1)}, fileinput.File{File: file(t, "y.png", 1)}
	h.app.Post(func() {
		if err := ctl.Add(x, y); err != nil {
			t.Error(err)
		}
	})
	h.app.Settle()
	h.want(t, "x.txt")
	if h.lastChange() != "imperative/programmatic" || !slices.Equal(h.rejects, []string{"y.png:file-type"}) {
		t.Fatalf("changes %q rejects %q", h.changes, h.rejects)
	}
	h.app.Post(func() {
		if got := ctl.Rejections(); len(got) != 1 {
			t.Errorf("rejections %v", got)
		}
		if err := ctl.Remove(0); err != nil {
			t.Error(err)
		}
	})
	h.want(t)
	h.app.Post(func() { _ = ctl.Open() })
	h.app.Settle()
	if len(h.app.FilePicks) != 1 {
		t.Fatal("Open did not show the picker")
	}
}

func TestWindowDropzoneTarget(t *testing.T) {
	ctl := fileinput.NewController()
	var dragging bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return fileinput.Dropzone{Target: ctl, View: core.View{TestID: "window", Class: "data-dragging:opacity-25", Children: []core.Node{
			core.View{TestID: "content", Children: text("App")},
			fileinput.Root{Multiple: true, Controller: ctl, View: core.View{Label: "Files", Children: []core.Node{
				fileinput.Dropzone{View: core.View{TestID: "zone", Children: text("Drop")}},
				fileinput.List{Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
					return fileinput.Item{View: core.View{TestID: "item-" + file().Name, Children: text(file().Name)}}
				}},
			}}},
			core.Show{When: func() bool { dragging = ctl.Dragging(); return false }},
		}}}
	}, contract.Desktop)
	dir := disk(t, map[string]int{"a.txt": 1, "b.txt": 1})
	app.DropFiles("id:content", fileURL(filepath.Join(dir, "a.txt")))
	if !app.Exists("id:item-a.txt") {
		t.Fatalf("a drop on the window did not reach the input\n%s", app.Dump())
	}
	app.DropFiles("id:zone", fileURL(filepath.Join(dir, "b.txt")))
	if !app.Exists("id:item-b.txt") {
		t.Fatal("the inner dropzone did not take its drop")
	}
	if dragging || app.Find("id:window").Style.Opacity == 0.25 || app.Find("id:window").Props.Role != core.RoleNone {
		t.Fatal("dragging held after the drop")
	}
}

func TestAgent(t *testing.T) {
	h := start(t, fileinput.Root{Multiple: true, DefaultValue: many(t)})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Attachments"},
		Components: []contract.ComponentCheck{{
			Ref: "Attachments", Kind: "fileinput", Actions: []string{"remove", "clear"},
			State: map[string]any{"value": []string{"a.txt", "b.txt", "c.txt"}},
			Items: []string{"a.txt", "b.txt", "c.txt"},
		}},
	})
	if !h.act("remove", "b.txt") {
		t.Fatal("remove failed")
	}
	h.want(t, "a.txt", "c.txt")
	if h.lastChange() != "imperative/agent" {
		t.Fatalf("changes %q", h.changes)
	}
	if h.act("remove", "zzz") {
		t.Fatal("removing a missing file succeeded")
	}
	// Removals by an agent end the last refusal, as a person's do.
	h.app.DropFiles("id:zone", fileURL(filepath.Join(disk(t, map[string]int{"d/x.txt": 1}), "d")))
	if h.app.Find("id:zone").Style.Opacity != 0.5 {
		t.Fatal("no rejected state after a refused drop")
	}
	if !h.act("clear") {
		t.Fatal("clear failed")
	}
	h.want(t)
	if h.app.Find("id:zone").Style.Opacity == 0.5 {
		t.Fatal("clear kept the rejected state")
	}
}

func TestHelpers(t *testing.T) {
	for size, want := range map[int64]string{
		0: "0 B", 999: "999 B", 1000: "1 KB", 1500: "1.5 KB", 999_949: "999.9 KB", 999_999: "1 MB",
		12_000_000: "12 MB", 3_400_000_000: "3.4 GB", -2048: "-2 KB",
	} {
		if got := fileinput.FormatFileSize(size); got != want {
			t.Errorf("FormatFileSize(%d) = %q, want %q", size, got, want)
		}
	}
	if got := fileinput.FormatFileSizeBinary(1536); got != "1.5 KiB" {
		t.Errorf("FormatFileSizeBinary(1536) = %q", got)
	}
	if got := fileinput.FormatFileSizeBinary(1 << 20); got != "1 MiB" {
		t.Errorf("FormatFileSizeBinary(1MiB) = %q", got)
	}
	if got := fileinput.RelativePath(fileinput.File{File: core.File{Name: "a"}}); got != "a" {
		t.Errorf("RelativePath = %q", got)
	}
	if got := fileinput.RelativePath(fileinput.File{File: core.File{Name: "a"}, RelativePath: "d/a"}); got != "d/a" {
		t.Errorf("RelativePath = %q", got)
	}
	for name, want := range map[string]bool{
		".DS_Store": true, "._x.jpg": true, "Thumbs.db": true, "desktop.ini": true, "__MACOSX": true,
		"$RECYCLE.BIN": true, ".git": false, "photo.jpg": false, ".env": false,
	} {
		if fileinput.IsSystemFile(name) != want {
			t.Errorf("IsSystemFile(%q) = %v", name, !want)
		}
	}
}

// pngBytes is a 1×1 PNG.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x35\x81\x84\x00\x00\x00\x00IEND\xaeB`\x82")
}
