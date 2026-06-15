package main

import (
	"flag"
	"fmt"
	"log"

	"salesdeal/client/internal/sync"
)

func main() {
	apiBaseURL := flag.String("api-base-url", "http://localhost:8080", "cloud API base URL")
	dryRun := flag.Bool("dry-run", true, "scan and print sync intent without uploading")
	flag.Parse()

	cfg := sync.Config{
		APIBaseURL: *apiBaseURL,
		DryRun:     *dryRun,
	}

	if err := sync.Run(cfg); err != nil {
		log.Fatal(err)
	}

	fmt.Println("sync-client completed")
}
