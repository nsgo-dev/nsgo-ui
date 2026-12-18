package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var rejected []fileinput.Rejection

// Attachments takes images and PDFs chosen, dropped or pasted, up to five
// of 10 MB each.
func Attachments(cx *core.Scope) core.Node {
	return fileinput.Root{
		Multiple: true,
		Accept:   []string{"image/*", ".pdf"},
		MaxFiles: 5,
		MaxSize:  10 << 20,
		OnReject: func(rs []fileinput.Rejection, _ *primitive.Details) { rejected = rs },
		View: core.View{Label: "Attachments", Style: core.Style{Gap: 8}, Children: []core.Node{
			fileinput.Dropzone{Paste: true, View: core.View{TestID: "drop", Class: "data-dragging:opacity-50", Children: []core.Node{
				fileinput.Trigger{View: core.View{TestID: "choose", Children: text("Choose files")}},
			}}},
			fileinput.List{View: core.View{TestID: "files"}, Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
				name := fileinput.RelativePath(file())
				return fileinput.Item{View: core.View{TestID: name, Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					core.Text{ContentFunc: func() string { return name + " · " + fileinput.FormatFileSize(file().Size) }},
					fileinput.ItemRemove{View: core.View{Label: "Remove " + name, Children: text("×")}},
				}}}
			}},
		}},
	}
}

func TestAttachments(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Attachments(cx)
	}, contract.Desktop)
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "a.png", Size: 2048, Path: "/p/a.png"}, {Name: "b.pdf", Size: 10, Path: "/p/b.pdf"}, {Name: "c.zip", Size: 1, Path: "/p/c.zip"}}
	}
	app.Press("id:choose")
	if len(rejected) != 1 || rejected[0].Reasons[0] != fileinput.RejectFileType {
		t.Fatalf("rejected %+v", rejected)
	}
	contract.CheckPattern(t, app, contract.PatternListbox, contract.PatternOptions{Selector: "id:files", Items: []string{"id:a.png", "id:b.pdf"}})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Attachments", Kind: "fileinput", State: map[string]any{"value": []string{"a.png", "b.pdf"}}}},
	})
}
