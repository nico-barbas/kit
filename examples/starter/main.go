package main

import (
	"log"

	_ "github.com/mattn/go-sqlite3"
	"github.com/nico-barbas/kit/core"
	"github.com/nico-barbas/kit/examples/starter/handlers"
)

func main() {
	log.Println("Starting server..")

	app, err := core.NewApp(&core.AppCreateInfo{Port: 8080})
	if err != nil {
		log.Fatal(err)
	}

	h := handlers.Handlers{}

	app.Handle("GET /", h.HandleHomView)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
