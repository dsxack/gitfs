package main

import (
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type mountMenuItems struct {
	repository, folder *application.MenuItem
	open, unmount      *application.MenuItem
}

func addMountMenuItems(menu *application.Menu) mountMenuItems {
	items := mountMenuItems{
		repository: menu.Add("").SetEnabled(false),
		folder:     menu.Add("").SetEnabled(false),
		open:       menu.Add("Open mounted folder"),
		unmount:    menu.Add("Unmount"),
	}
	items.sync("", "")
	return items
}

func (items mountMenuItems) sync(repository, folder string) {
	mounted := repository != "" && folder != ""
	if mounted {
		items.repository.SetLabel("Repository: " + filepath.Base(repository)).SetTooltip(repository)
		items.folder.SetLabel("Mounted at: " + folder).SetTooltip(folder)
	}
	items.repository.SetHidden(!mounted)
	items.folder.SetHidden(!mounted)
	items.open.SetHidden(!mounted)
	items.unmount.SetHidden(!mounted)
}
