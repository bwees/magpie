package main

import (
	"context"
	"log/slog"
	"os"

	"magpie/internal/app"
	"magpie/internal/platform/config"
	"magpie/internal/platform/db"
	"magpie/internal/platform/restart"

	"github.com/bwees/gusset"
)

func main() {
	if serves := len(os.Args) == 1 || os.Args[1] == "serve"; serves {
		// A restore replaces the file, so it must occur before the application opens the database.
		if err := db.ApplyStagedRestore(context.Background(), config.DataDir()); err != nil {
			slog.Error("restore the backup", "error", err)
			os.Exit(1)
		}
	}

	restarts := &restart.Request{}
	gusset.Main(app.New(restarts))

	if restarts.Asked() {
		slog.Info("restarting")
		if err := restart.Exec(); err != nil {
			slog.Error("restart failed", "error", err)
			os.Exit(1)
		}
	}
}
