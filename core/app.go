package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"
)

const (
	appFlagDebug = 1 << iota
	appFlagHasFileServer
	appFlagHasLoggerMiddleware
)

type (
	appFlags uint32

	App struct {
		flags appFlags

		port         uint16
		logger       *slog.Logger
		mux          *http.ServeMux
		server       *http.Server
		middlewares  []Middleware
		errorHandler ErrorHandlerFunc
	}

	Group struct {
		app         *App
		middlewares []Middleware
	}

	HandlerFunc      func(w http.ResponseWriter, r *http.Request) error
	ErrorHandlerFunc func(w http.ResponseWriter, r *http.Request, err error)
	Middleware       func(http.Handler) http.Handler

	AppCreateInfo struct {
		Logger *slog.Logger
		Port   uint16

		// flags
		Debug bool

		// timeouts
		ReadHeaderTimeout time.Duration
		ReadTimeout       time.Duration
		WriteTimeout      time.Duration
		IdleTimeout       time.Duration

		ErrorHandler ErrorHandlerFunc
	}
)

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 45 * time.Second
	defaultIdleTimeout       = 120 * time.Second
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
		middlewares: []Middleware{},
	}

	l := info.Logger
	if l == nil {
		l = slog.Default()
	}
	app.logger = l

	if info.Debug {
		app.flags |= appFlagDebug
	}

	eh := info.ErrorHandler
	if eh == nil {
		eh = func(w http.ResponseWriter, r *http.Request, err error) {
			app.logger.Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}
	app.errorHandler = eh

	readHeaderTimeout := info.ReadHeaderTimeout
	if readHeaderTimeout == 0 {
		readHeaderTimeout = defaultReadHeaderTimeout
	}

	readTimeout := info.ReadTimeout
	if readTimeout == 0 {
		readTimeout = defaultReadTimeout
	}

	writeTimeout := info.WriteTimeout
	if writeTimeout == 0 {
		writeTimeout = defaultWriteTimeout
	}

	idleTimeout := info.IdleTimeout
	if idleTimeout == 0 {
		idleTimeout = defaultIdleTimeout
	}

	app.server = &http.Server{
		Addr:              fmt.Sprintf(":%d", info.Port),
		Handler:           app.mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	return app, nil
}

func (app *App) Static(path string, dirFS fs.FS) error {
	if app.flags&appFlagHasFileServer != 0 {
		return fmt.Errorf("app already has static file server")
	}

	staticFS := http.StripPrefix(path, http.FileServer(http.FS(dirFS)))

	handler := staticFS
	if app.flags&appFlagDebug != 0 {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			staticFS.ServeHTTP(w, r)
		})
	}

	app.mux.HandleFunc("GET "+path, handler.ServeHTTP)

	app.flags |= appFlagHasFileServer
	app.logger.Debug("Mounting static directory..")

	return nil
}

func (app *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app.server.Handler = chain(app.mux, app.middlewares)

	errCh := make(chan error, 1)
	go func() {
		app.logger.Info("Starting server..", "addr", fmt.Sprintf("http://localhost:%d ", app.port))
		errCh <- app.server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	stop()

	app.logger.Info("Shutting down server.. waiting for inflight requests")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := app.server.Shutdown(shutdownCtx); err != nil {
		app.server.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	app.logger.Info("Server stopped")
	return nil
}

func (app *App) Group(mws ...Middleware) *Group {
	return &Group{app: app, middlewares: slices.Clone(mws)}
}

func (app *App) Use(mw Middleware) {
	app.middlewares = append(app.middlewares, mw)
}

func (app *App) Handle(pattern string, handler HandlerFunc) {
	app.internalHandle(pattern, app.handleWithError(handler))
}

func (app *App) handleWithError(handler HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := handler(w, r)
		if err != nil {
			app.errorHandler(w, r, err)
		}
	}
}

func (app *App) internalHandle(pattern string, handler http.Handler) {
	app.mux.Handle(pattern, handler)
}

func (g *Group) Group(mws ...Middleware) *Group {
	return &Group{app: g.app, middlewares: slices.Concat(g.middlewares, mws)}
}

func (g *Group) Use(mw Middleware) {
	g.middlewares = append(g.middlewares, mw)
}

func (g *Group) Handle(pattern string, handler HandlerFunc) {
	g.app.internalHandle(pattern, chain(g.app.handleWithError(handler), g.middlewares))
}

//----------------------------Other crap----------------------------//

func chain(h http.Handler, mws []Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i -= 1 {
		h = mws[i](h)
	}

	return h
}

//------------------------Logger middleware-------------------------//
// NOTE(nico): here and not as a separate module because it is easier
// and not something that needs to modular
