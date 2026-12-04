package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"

	"github.com/dsxack/gitfs/internal/cli"
	"github.com/dsxack/gitfs/macos/app/backend"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed frontend
var frontend embed.FS

//go:embed tray.png
var trayIcon []byte

var version string

type MountService struct {
	app            *application.App
	mu             sync.Mutex
	mounted        *backend.Mount
	onMountChanged func(repository, path string)
}

func (s *MountService) ChooseFolder() (string, error) {
	return s.app.Dialog.OpenFile().SetTitle("Choose a folder").CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection()
}

func (s *MountService) Mount(repo, folder string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mounted != nil {
		return "", fmt.Errorf("unmount %s before mounting another repository", s.mounted.Path())
	}
	mounted, err := backend.Open(repo, folder, false)
	if err != nil {
		return "", err
	}
	s.setMount(mounted)
	go func() {
		mounted.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.mounted == mounted {
			s.setMount(nil)
			s.app.Event.Emit("gitfs:status", "Unmounted.", false)
		}
	}()
	return mounted.Path(), nil
}

func (s *MountService) Unmount() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mounted == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.mounted.Unmount(ctx); err != nil {
		return err
	}
	s.setMount(nil)
	return nil
}

// setMount is called under mu so tray updates are queued in mount order.
func (s *MountService) setMount(mounted *backend.Mount) {
	s.mounted = mounted
	if mounted == nil {
		s.onMountChanged("", "")
		return
	}
	s.onMountChanged(mounted.Repository(), mounted.Path())
}

func (s *MountService) Reveal() error {
	s.mu.Lock()
	mounted := s.mounted
	s.mu.Unlock()
	if mounted == nil {
		return fmt.Errorf("no repository is mounted in this session")
	}
	return s.app.Env.OpenFileManager(mounted.Path(), false)
}

func main() {
	if len(os.Args) > 1 {
		if err := cli.Run(os.Args[1:], version, mountFromCLI); err != nil {
			os.Exit(1)
		}
		return
	}
	runApp()
}

func runApp() {
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	service := &MountService{}
	profiles := &ProfileService{}
	defer profiles.SetEnabled(false)
	app := application.New(application.Options{
		Name:     "GitFS",
		Mac:      application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Services: []application.Service{application.NewService(service), application.NewService(profiles)},
	})
	service.app = app
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "GitFS", Width: 620, Height: 410, MinWidth: 480, MinHeight: 360, URL: "/",
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		window.Hide()
		event.Cancel()
	})
	show := func() { window.Show(); window.Focus() }
	report := func(action func() error, success string) {
		go func() {
			if err := action(); err != nil {
				app.Event.Emit("gitfs:status", err.Error(), true)
				return
			}
			if success != "" {
				app.Event.Emit("gitfs:status", success, false)
			}
		}()
	}
	tray := app.SystemTray.New()
	tray.SetTemplateIcon(trayIcon)
	tray.SetTooltip("GitFS")
	menu := app.NewMenu()
	menu.Add("Show GitFS").OnClick(func(_ *application.Context) { show() })
	mountedItems := addMountMenuItems(menu)
	mountedItems.open.OnClick(func(_ *application.Context) { report(service.Reveal, "") })
	mountedItems.unmount.OnClick(func(_ *application.Context) {
		show()
		report(service.Unmount, "Unmounted.")
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(_ *application.Context) {
		go func() {
			if err := service.Unmount(); err != nil {
				app.Event.Emit("gitfs:status", err.Error(), true)
				show()
				return
			}
			app.Quit()
		}()
	})
	tray.SetMenu(menu)
	service.onMountChanged = func(repository, path string) {
		application.InvokeAsync(func() { mountedItems.sync(repository, path) })
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
