package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFormInputsSection(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return formInputsSection(newTheme(cx))
	}, contract.Desktop)

	// ScrubArea adjusts zoom scale and commits once.
	app.Drag("id:fi-scrub", core.Point{X: 16})
	if app.Find("id:fi-num").Text != "2" {
		t.Fatalf("scrub zoom = %q, want 2", app.Find("id:fi-num").Text)
	}

	// OTP input accepts alphanumeric characters and commits on complete.
	app.Focus("id:fi-otp-0")
	if !app.Exists("id:fi-caret-0") {
		t.Fatal("fake caret should show on focused empty slot 0")
	}
	app.Paste("id:fi-otp-0", core.PasteEvent{Text: "AB12CD"})
	if app.Find("id:fi-otp-committed").Text != "AB12CD" {
		t.Fatalf("otp committed = %q, want AB12CD", app.Find("id:fi-otp-committed").Text)
	}

	// Password input shows caps lock on uppercase without shift and re-hides on submit.
	app.Press("id:fi-pwd-toggle")
	if app.Find("id:fi-pwd").Input.Masked {
		t.Fatal("password should be visible after toggle")
	}
	app.Focus("id:fi-pwd")
	app.Type("id:fi-pwd", "A")
	if !app.Exists("id:fi-caps") {
		t.Fatal("caps lock indicator should show")
	}
	app.Press("id:fi-pwd-submit")
	if !app.Find("id:fi-pwd").Input.Masked {
		t.Fatal("password should re-hide on form submit")
	}

	// Token input resolves valid email asynchronously and marks invalid one unresolved.
	app.Focus("id:fi-tok-input")
	app.Type("id:fi-tok-input", "Alice@Example.com")
	app.Key("mod+enter")
	app.Advance(200 * time.Millisecond)
	if !app.Exists("id:fi-tok-alice@example.com") {
		t.Fatal("resolved lowercase email token should appear")
	}
	app.Type("id:fi-tok-input", "not-an-email")
	app.Key("mod+enter")
	app.Advance(200 * time.Millisecond)
	if !app.Find("id:fi-tok-not-an-email").Props.Invalid {
		t.Fatal("invalid email should stay unresolved and invalid")
	}
}
