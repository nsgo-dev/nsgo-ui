package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPlaygroundLanguageSwitcherLive(t *testing.T) {
	wall := time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)
	app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(1180, 900), nsgotest.WallTime(wall))

	// Starts in English with English selected in the sidebar language switcher.
	if !app.Find("id:sidebar-language-en").Props.Selected {
		t.Fatal("English should be selected initially")
	}
	if got := app.Find("id:catalog-heading-forms").Text; got != "Forms" {
		t.Fatalf("initial Forms heading = %q, want Forms", got)
	}
	if got := app.Find("id:agent-console-title").Text; got != "Agent Console" {
		t.Fatalf("initial console title = %q, want Agent Console", got)
	}
	if got := app.Find("id:agent-status").Text; got != "Ready" {
		t.Fatalf("initial status = %q, want Ready", got)
	}
	if got := app.Find("id:observe-log").Text; got != "(no changes yet)" {
		t.Fatalf("initial observe-log = %q, want (no changes yet)", got)
	}
	if got := app.Find("id:history-log").Text; got != "(no changes yet)" {
		t.Fatalf("initial history-log = %q, want (no changes yet)", got)
	}
	if got := app.Find("id:sidebar-scheme").Props.Label; got != "Color scheme" {
		t.Fatalf("initial scheme label = %q, want Color scheme", got)
	}
	if got := app.Find("id:sidebar-language").Props.Label; got != "Language" {
		t.Fatalf("initial language label = %q, want Language", got)
	}

	// Open Dates group and verify English calendar formatting.
	app.Press("id:catalog-tab-dates")
	if got := app.Find("id:catalog-heading-dates").Text; got != "Dates" {
		t.Fatalf("Dates heading = %q, want Dates", got)
	}
	enDay := "id:due-grid-0 >> label:" + date.FormatDate(date.MustParseISO("2026-11-10"), "en", date.FormatOptions{Style: date.Full})
	if !app.Exists(enDay) {
		t.Fatalf("expected English calendar day %q", enDay)
	}

	// Switch to Simplified Chinese live without restarting.
	app.Press("id:sidebar-language-zh-CN")
	if !app.Find("id:sidebar-language-zh-CN").Props.Selected {
		t.Fatal("Simplified Chinese should be selected after switching")
	}
	if got, _ := app.Storage().GetItem(languageStorageKey); got != "zh-CN" {
		t.Fatalf("stored language = %q, want zh-CN", got)
	}

	// Active group is preserved and localized.
	if !app.Find("id:catalog-tab-dates").Props.Selected || !app.Exists("id:catalog-panel-dates") {
		t.Fatal("switching language should keep the Dates group active")
	}
	if got := app.Find("id:catalog-tab-forms").Props.Label; got != "表单" {
		t.Fatalf("zh-CN Forms tab label = %q, want 表单", got)
	}
	if got := app.Find("id:catalog-heading-dates").Text; got != "日期" {
		t.Fatalf("zh-CN Dates heading = %q, want 日期", got)
	}
	if got := app.Find("id:sidebar-scheme").Props.Label; got != "外观" {
		t.Fatalf("zh-CN scheme label = %q, want 外观", got)
	}
	if got := app.Find("id:sidebar-scheme-light").Props.Label; got != "浅色" {
		t.Fatalf("zh-CN Light label = %q, want 浅色", got)
	}
	if got := app.Find("id:sidebar-language").Props.Label; got != "语言" {
		t.Fatalf("zh-CN language label = %q, want 语言", got)
	}

	// Agent Console UI chrome updates live to Simplified Chinese.
	if got := app.Find("id:agent-console-title").Text; got != "智能体控制台" {
		t.Fatalf("zh-CN console title = %q, want 智能体控制台", got)
	}
	if got := app.Find("id:agent-status").Text; got != "就绪" {
		t.Fatalf("zh-CN status = %q, want 就绪", got)
	}
	if got := app.Find("id:history-log").Text; !strings.HasPrefix(got, "第 2 / 2 步") {
		t.Fatalf("zh-CN history-log = %q, want prefix 第 2 / 2 步", got)
	}
	if !app.Exists("id:scenario-configure >> text:配置项目") {
		t.Fatal("zh-CN Configure project button should show 配置项目")
	}

	// Locale-aware calendar and time components follow zh-CN live.
	zhDay := "id:due-grid-0 >> label:" + date.FormatDate(date.MustParseISO("2026-11-10"), "zh-CN", date.FormatOptions{Style: date.Full})
	if !app.Exists(zhDay) {
		t.Fatalf("expected Simplified Chinese calendar day %q", zhDay)
	}
	if v := app.Find("id:alarm-segments >> label:AM/PM").Props.Value; v.Text != "上午" {
		t.Fatalf("zh-CN alarm period = %q, want 上午", v.Text)
	}

	// Approval banner renders in Simplified Chinese.
	app.Press("id:scenario-delete")
	settleUntil(t, app, "zh-CN approval banner", func() bool {
		return app.Exists("id:confirm-message") && strings.Contains(app.Find("id:confirm-message").Text, "智能体请求对「Delete project」执行 open")
	})
	if !app.Exists("id:confirm-approve >> text:批准") || !app.Exists("id:confirm-deny >> text:拒绝") {
		t.Fatal("zh-CN approval buttons should show 批准 and 拒绝")
	}
	app.Press("id:confirm-deny")
	settleUntil(t, app, "dismiss approval banner", func() bool {
		return !app.Exists("id:confirm-banner")
	})

	// Switch back to English live and verify restoration.
	app.Press("id:sidebar-language-en")
	if !app.Find("id:sidebar-language-en").Props.Selected {
		t.Fatal("English should be selected after switching back")
	}
	if got, _ := app.Storage().GetItem(languageStorageKey); got != "en" {
		t.Fatalf("stored language = %q, want en", got)
	}
	if got := app.Find("id:catalog-heading-dates").Text; got != "Dates" {
		t.Fatalf("restored Dates heading = %q, want Dates", got)
	}
	if got := app.Find("id:agent-console-title").Text; got != "Agent Console" {
		t.Fatalf("restored console title = %q, want Agent Console", got)
	}
	if !app.Exists("id:scenario-configure >> text:Configure project") {
		t.Fatal("restored Configure project button should show Configure project")
	}
	if !app.Exists(enDay) {
		t.Fatalf("expected restored English calendar day %q", enDay)
	}
}

func TestPlaygroundLanguagePersistedOnStartup(t *testing.T) {
	app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(1180, 800),
		nsgotest.Storage(map[string]string{languageStorageKey: "zh-CN"}))

	if !app.Find("id:sidebar-language-zh-CN").Props.Selected {
		t.Fatal("persisted zh-CN language should be selected on startup")
	}
	if got := app.Find("id:catalog-heading-forms").Text; got != "表单" {
		t.Fatalf("startup zh-CN heading = %q, want 表单", got)
	}
	if got := app.Find("id:agent-console-title").Text; got != "智能体控制台" {
		t.Fatalf("startup zh-CN console title = %q, want 智能体控制台", got)
	}
	if got := app.Find("id:observe-log").Text; got != "（暂无变更）" {
		t.Fatalf("startup zh-CN observe-log = %q, want （暂无变更）", got)
	}
	if got := app.Find("id:history-log").Text; got != "（暂无变更）" {
		t.Fatalf("startup zh-CN history-log = %q, want （暂无变更）", got)
	}
}
