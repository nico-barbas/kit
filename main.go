package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "github.com/mattn/go-sqlite3"
	"github.com/nico-barbas/kit/handlers"
)

const (
	port = ":8080"
)

type App struct {
	db          *sql.DB
	mux         *http.ServeMux
	server      *http.Server
	middlewares []func(http.Handler) http.Handler
}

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

	app := newApp(db)
	h := handlers.Handlers{}

	app.Handle("GET /", h.HandleHomView)
	if err := app.server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func newApp(db *sql.DB) *App {
	app := &App{
		db:          db,
		mux:         http.NewServeMux(),
		middlewares: []func(http.Handler) http.Handler{},
	}

	app.server = &http.Server{
		Addr:    port,
		Handler: app.mux,
	}

	fs := http.FileServer(http.Dir("static"))

	app.mux.HandleFunc("GET /static/", http.StripPrefix("/static/", fs).ServeHTTP)
	app.mux.HandleFunc("HEAD /static/", http.StripPrefix("/static/", fs).ServeHTTP)
	return app
}

func (app *App) Use(mw func(http.Handler) http.Handler) {
	app.middlewares = append(app.middlewares, mw)
}

func (app *App) Handle(pattern string, handler func(w http.ResponseWriter, r *http.Request)) {
	app.internalHandle(pattern, http.HandlerFunc(handler))
}

func (app *App) internalHandle(pattern string, handler http.Handler) {
	for i := len(app.middlewares) - 1; i >= 0; i -= 1 {
		handler = app.middlewares[i](handler)
	}

	app.mux.Handle(pattern, handler)
}
