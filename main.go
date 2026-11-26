package main

import (
	"github.com/mateconpizza/gm/cmd"
	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/sys/cleanup"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	app := application.New(
		application.WithBuildInfo(version, commit, date),
		application.WithLogger(application.InitialLog()),
	)

	if err := app.Setup(); err != nil {
		app.Exit(err)
	}

	if err := app.LoadConfig(); err != nil {
		app.Exit(err)
	}
	defer cleanup.Run()

	root := cmd.NewRootCmd(app)
	cmd.Setup(root, app)

	if err := cmd.Execute(root, app.Abort()); err != nil {
		app.Exit(err)
	}
}
