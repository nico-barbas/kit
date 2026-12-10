package handlers

import (
	"net/http"

	"github.com/nico-barbas/kit/examples/starter/views"
)

type Handlers struct{}

func (h *Handlers) HandleHomeView(w http.ResponseWriter, r *http.Request) error {
	return views.Layout(
		views.LayoutParams{Title: "home"},
		views.HomeView(),
	).Render(r.Context(), w)
}
