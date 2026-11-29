package handler

import (
	"net/http"
	"strings"

	"github.com/twizzcode/apotek-pos/internal/service"
)

type PenjualanHandler struct {
	Svc  *service.PenjualanService
	View *Renderer
}

// Kasir menampilkan halaman kasir beserta hasil pencarian obat.
func (h *PenjualanHandler) Kasir(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))

	obat, err := h.Svc.Cari(r.Context(), q)
	if err != nil {
		gagal(w, err)
		return
	}

	h.View.Tampil(w, r, "kasir/index.html", PageData{
		Title: "Kasir",
		Data:  obat,
		Query: q,
	})
}
