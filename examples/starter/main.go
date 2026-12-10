package main

import (
	"log"
	"os"

	"github.com/nico-barbas/kit/core"
	"github.com/nico-barbas/kit/examples/starter/handlers"
)

func main() {
	app, err := core.NewApp(&core.AppCreateInfo{Port: 8080})
	if err != nil {
		log.Fatal(err)
	}

	if err := app.Static("/static/", os.DirFS("static")); err != nil {
		log.Fatal(err)
	}
	registerRoutes(app)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func registerRoutes(app *core.App) {
	h := &handlers.Handlers{}

	app.Handle("GET /{$}", h.HandleHomeView)
}
