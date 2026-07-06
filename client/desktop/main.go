package main

import (
	"context"
	"embed"

	"salesdeal/client/internal/wailsshell"
)

//go:embed all:frontend/dist
var frontendAssets embed.FS

func main() {
	if err := wailsshell.RunDesktopApp(context.Background(), wailsshell.BootstrapOptions{
		AppName:          "Local Sync Utility",
		BundleIdentifier: "com.briancrm.localsync",
		FrontendAssets:   frontendAssets,
		UseKeychain:      true,
	}); err != nil {
		panic(err)
	}
}
