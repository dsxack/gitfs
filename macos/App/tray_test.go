package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestTrayOnlyShowsActionsForAnActiveMount(t *testing.T) {
	tray := addMountMenuItems(application.NewMenu())
	assertHidden := func(hidden bool) {
		t.Helper()
		for _, item := range []*application.MenuItem{tray.repository, tray.folder, tray.open, tray.unmount} {
			if got := item.Hidden(); got != hidden {
				t.Errorf("%q hidden = %t; want %t", item.Label(), got, hidden)
			}
		}
	}
	assertHidden(true)
	tray.sync("/projects/example.git", "/mnt/example")
	assertHidden(false)
	if tray.repository.Label() != "Repository: example.git" || tray.folder.Label() != "Mounted at: /mnt/example" {
		t.Errorf("wrong mount details: %q, %q", tray.repository.Label(), tray.folder.Label())
	}
	if tray.repository.Tooltip() != "/projects/example.git" || tray.repository.Enabled() || tray.folder.Enabled() {
		t.Errorf("mount details should be informational")
	}
	if !tray.open.Enabled() || !tray.unmount.Enabled() {
		t.Errorf("mounted volume actions should be enabled")
	}
	tray.sync("", "")
	assertHidden(true)
	tray.sync("/projects/other", "/mnt/other")
	assertHidden(false)
	if tray.repository.Label() != "Repository: other" || tray.folder.Label() != "Mounted at: /mnt/other" {
		t.Errorf("second mount retained stale details")
	}
}
