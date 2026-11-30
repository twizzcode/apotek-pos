package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/service"
	"github.com/twizzcode/apotek-pos/internal/middleware"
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

// Bayar menyimpan transaksi penjualan.
func (h *PenjualanHandler) Bayar(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Items []model.ItemKeranjang
		Bayar int64
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Data transaksi tidak valid", http.StatusBadRequest)
		return
	}
	user, ok := middleware.User(r)
	if !ok {
		http.Error(w, "Silakan login", http.StatusUnauthorized)
		return
	}

	_, err := h.Svc.Bayar(r.Context(), int64(user.ID), input.Items, input.Bayar)
	switch {
	case errors.Is(err, model.ErrAlokasiGagal),
		errors.Is(err, model.ErrItemTidakTersedia),
		errors.Is(err, model.ErrBayarKurang):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		gagal(w, err)
	default:
		w.WriteHeader(http.StatusCreated)
	}
}
