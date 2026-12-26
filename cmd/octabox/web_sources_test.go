package main

import (
	"bytes"
	"os"
	"testing"
)

// The browser bundle must be exactly the ordered concatenation of its sources.
func TestWebBundleMatchesSources(t *testing.T) {
	app, err := os.ReadFile("../../ui-src/app.js")
	if err != nil {
		t.Fatal(err)
	}
	sessionViews, err := os.ReadFile("../../ui-src/session-views.js")
	if err != nil {
		t.Fatal(err)
	}
	liveRuntime, err := os.ReadFile("../../ui-src/live-runtime.js")
	if err != nil {
		t.Fatal(err)
	}
	stateCoordinator, err := os.ReadFile("../../ui-src/state-coordinator.js")
	if err != nil {
		t.Fatal(err)
	}
	confirmation, err := os.ReadFile("../../ui-src/confirm.js")
	if err != nil {
		t.Fatal(err)
	}
	profileEditor, err := os.ReadFile("../../ui-src/profile-editor.js")
	if err != nil {
		t.Fatal(err)
	}
	importUI, err := os.ReadFile("../../ui-src/import.js")
	if err != nil {
		t.Fatal(err)
	}
	profileSave, err := os.ReadFile("../../ui-src/profile-save.js")
	if err != nil {
		t.Fatal(err)
	}
	profileFill, err := os.ReadFile("../../ui-src/profile-fill.js")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := os.ReadFile("../../ui-src/probe.js")
	if err != nil {
		t.Fatal(err)
	}
	profileActions, err := os.ReadFile("../../ui-src/profile-actions.js")
	if err != nil {
		t.Fatal(err)
	}
	profileHelp, err := os.ReadFile("../../ui-src/profile-help.js")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := os.ReadFile("../../ui-src/app-settings.js")
	if err != nil {
		t.Fatal(err)
	}
	selectUI, err := os.ReadFile("../../ui-src/panel-select.js")
	if err != nil {
		t.Fatal(err)
	}
	inbounds, err := os.ReadFile("../../ui-src/inbounds.js")
	if err != nil {
		t.Fatal(err)
	}
	service, err := os.ReadFile("../../ui-src/service.js")
	if err != nil {
		t.Fatal(err)
	}
	restore, err := os.ReadFile("../../ui-src/restore.js")
	if err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile("../../ui-src/app-main.js")
	if err != nil {
		t.Fatal(err)
	}
	domSync, err := os.ReadFile("../../ui-src/dom-sync.js")
	if err != nil {
		t.Fatal(err)
	}
	monitor, err := os.ReadFile("../../ui-src/monitor.js")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.ReadFile("../../ui-src/app-init.js")
	if err != nil {
		t.Fatal(err)
	}
	logs, err := os.ReadFile("../../ui-src/logs.js")
	if err != nil {
		t.Fatal(err)
	}
	update, err := os.ReadFile("../../ui-src/update.js")
	if err != nil {
		t.Fatal(err)
	}
	groups, err := os.ReadFile("../../ui-src/groups.js")
	if err != nil {
		t.Fatal(err)
	}
	tail, err := os.ReadFile("../../ui-src/app-tail.js")
	if err != nil {
		t.Fatal(err)
	}
	geo, err := os.ReadFile("../../ui-src/geo.js")
	if err != nil {
		t.Fatal(err)
	}
	clients, err := os.ReadFile("../../ui-src/clients.js")
	if err != nil {
		t.Fatal(err)
	}
	subscriptions, err := os.ReadFile("../../ui-src/subscriptions.js")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	want := append(app, sessionViews...)
	want = append(want, liveRuntime...)
	want = append(want, stateCoordinator...)
	want = append(want, confirmation...)
	want = append(want, profileEditor...)
	want = append(want, importUI...)
	want = append(want, profileSave...)
	want = append(want, profileFill...)
	want = append(want, probe...)
	want = append(want, profileActions...)
	want = append(want, profileHelp...)
	want = append(want, settings...)
	want = append(want, selectUI...)
	want = append(want, inbounds...)
	want = append(want, service...)
	want = append(want, restore...)
	want = append(want, main...)
	want = append(want, domSync...)
	want = append(want, monitor...)
	want = append(want, init...)
	coreWatch, err := os.ReadFile("../../ui-src/core-watch.js")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, coreWatch...)
	want = append(want, logs...)
	want = append(want, update...)
	want = append(want, groups...)
	want = append(want, tail...)
	want = append(want, geo...)
	want = append(want, clients...)
	want = append(want, subscriptions...)
	if !bytes.Equal(want, bundle) {
		t.Fatal("web/app.js is stale; run sh scripts/build-web.sh")
	}
}
