package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/twizzcode/apotek-pos/internal/model"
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

// Hitung mengecek isi keranjang dan mengembalikan total dari server.
func (h *PenjualanHandler) Hitung(w http.ResponseWriter, r *http.Request) {
	var items []model.ItemKeranjang
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
		http.Error(w, "Data keranjang tidak valid", http.StatusBadRequest)
		return
	}

	keranjang, err := h.Svc.Hitung(r.Context(), items)
	var salah service.KeranjangError
	if errors.As(err, &salah) {
		http.Error(w, salah.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		gagal(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(keranjang)
}
