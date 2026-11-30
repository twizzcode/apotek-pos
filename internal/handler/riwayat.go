package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/service"
)

type RiwayatHandler struct {
	Svc  *service.RiwayatService
	View *Renderer
}

func (h *RiwayatHandler) Daftar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := model.RiwayatFilter{
		Dari:   q.Get("dari"),
		Sampai: q.Get("sampai"),
		Kode:   strings.TrimSpace(q.Get("kode")),
	}
	if v := q.Get("kasir"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Kasir tidak valid", http.StatusBadRequest)
			return
		}
		f.KasirID = id
	}

	data, err := h.Svc.Daftar(r.Context(), f)
	if errors.Is(err, model.ErrFilterTidakValid) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		gagal(w, err)
		return
	}
	h.View.Tampil(w, r, "penjualan/list.html", PageData{Title: "Riwayat Penjualan", Data: data})
}

func (h *RiwayatHandler) Detail(w http.ResponseWriter, r *http.Request) {
	h.tampilTransaksi(w, r, "penjualan/detail.html", "Detail Penjualan")
}

func (h *RiwayatHandler) Struk(w http.ResponseWriter, r *http.Request) {
	h.tampilTransaksi(w, r, "penjualan/struk.html", "Struk Penjualan")
}

func (h *RiwayatHandler) tampilTransaksi(w http.ResponseWriter, r *http.Request, file, judul string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	t, err := h.Svc.Detail(r.Context(), id)
	if errors.Is(err, model.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		gagal(w, err)
		return
	}
	h.View.Tampil(w, r, file, PageData{Title: judul, Data: t})
}
