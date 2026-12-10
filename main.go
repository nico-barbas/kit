package main

import (
	"database/sql"
	"log"
	"os"

	_ "github.com/mattn/go-sqlite3"
	"github.com/nico-barbas/kit/core"
	"github.com/nico-barbas/kit/handlers"
)

func main() {
	log.Println("Starting server..")

	databasePath := os.Getenv("DATABASE_PATH")
	if databasePath == "" {
		log.Fatal("DATABASE_PATH is not set")
	}
	db, err := sql.Open("sqlite3", "file:"+databasePath+"?_foreign_keys=on")

	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	app, err := core.NewApp(&core.AppCreateInfo{Port: 8080, DB: db})
	if err != nil {
		log.Fatal(err)
	}

	h := handlers.Handlers{}

	app.Handle("GET /", h.HandleHomView)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
