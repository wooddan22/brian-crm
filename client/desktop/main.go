package main

import (
	"context"

	"salesdeal/client/internal/wailsshell"
)

func main() {
	if err := wailsshell.RunDesktopApp(context.Background(), wailsshell.BootstrapOptions{
		AppName:          "Local Sync Utility",
		BundleIdentifier: "com.briancrm.localsync",
		UseKeychain:      true,
	}); err != nil {
		panic(err)
	}
}
