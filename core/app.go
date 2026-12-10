package core

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
)

type (
	App struct {
		port        uint16
		logger      *log.Logger
		mux         *http.ServeMux
		server      *http.Server
		middlewares []func(http.Handler) http.Handler
	}

	AppCreateInfo struct {
		Logger *log.Logger
		Port   uint16
	}
)

var (
	errInvalidPort = errors.New("invalid app port")
)

func NewApp(info *AppCreateInfo) (*App, error) {
	if info.Port == 0 {
		return nil, errInvalidPort
	}

	app := &App{
		port:        info.Port,
		mux:         http.NewServeMux(),
		middlewares: []func(http.Handler) http.Handler{},
	}

	l := info.Logger
	if l == nil {
		l = log.New(os.Stdout, "[kit]", log.LstdFlags|log.Lshortfile)
	}
	app.logger = l

	app.server = &http.Server{
		Addr:    fmt.Sprintf(":%d", info.Port),
		Handler: app.mux,
	}

	app.logger.Println("Mounting static directory..")
	// Might need more config for that
	fs := http.FileServer(http.Dir("static"))

	app.mux.HandleFunc("GET /static/", http.StripPrefix("/static/", fs).ServeHTTP)
	app.mux.HandleFunc("HEAD /static/", http.StripPrefix("/static/", fs).ServeHTTP)
	//

	return app, nil
}

func (app *App) Run() error {
	app.logger.Printf("Starting server.. http://localhost:%d\n", app.port)
	return app.server.ListenAndServe()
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
