package main

import (
	"context"
	"os"

	"github.com/ambi/idmagic/idmagic/shared/logging"
)

func main() {
	if err := RunWorker(); err != nil {
		logging.Error(context.Background(), "idmagic worker exited with error", "error", err)
		os.Exit(1)
	}
}
