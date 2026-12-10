package handlers

import (
	"net/http"

	"github.com/nico-barbas/kit/examples/starter/views"
)

type Handlers struct{}

func (h *Handlers) HandleHomView(w http.ResponseWriter, r *http.Request) {
	views.Layout(
		views.LayoutParams{Title: "home"},
		views.HomeView(),
	).Render(r.Context(), w)
}
