package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/repository"
)

type LaporanHandler struct {
	Repo  *repository.LaporanRepo
	Kasir *repository.RiwayatRepo
	View  *Renderer
}

func tanggalLaporanValid(dari, sampai string) bool {
	for _, tanggal := range []string{dari, sampai} {
		if tanggal != "" {
			t, err := time.Parse(time.DateOnly, tanggal)
			if err != nil || t.Year() < 1000 {
				return false
			}
		}
	}
	return dari == "" || sampai == "" || dari <= sampai
}

func (h *LaporanHandler) Stok(w http.ResponseWriter, r *http.Request) {
	h.stok(w, r, false, "laporan/stok.html", "Laporan Stok")
}

func (h *LaporanHandler) Kedaluwarsa(w http.ResponseWriter, r *http.Request) {
	h.stok(w, r, true, "laporan/kedaluwarsa.html", "Laporan Kedaluwarsa")
}

func (h *LaporanHandler) stok(w http.ResponseWriter, r *http.Request, ed bool, file, judul string) {
	q := r.URL.Query()
	f := repository.FilterStok{Obat: strings.TrimSpace(q.Get("q"))}
	if ed {
		f.Kategori = q.Get("kategori")
		switch f.Kategori {
		case "", "kedaluwarsa", "blokir", "peringatan":
		default:
			http.Error(w, "Kategori tidak valid", http.StatusBadRequest)
			return
		}
	} else {
		f.Status, f.Dari, f.Sampai = q.Get("status"), q.Get("dari"), q.Get("sampai")
		if f.Status == "" {
			f.Status = "tersedia"
		}
		switch f.Status {
		case "tersedia", "semua", "kosong":
		default:
			http.Error(w, "Status stok tidak valid", http.StatusBadRequest)
			return
		}
		if !tanggalLaporanValid(f.Dari, f.Sampai) {
			http.Error(w, "Rentang ED tidak valid", http.StatusBadRequest)
			return
		}
	}
	data, err := h.Repo.Stok(r.Context(), f, ed)
	if err != nil {
		gagal(w, err)
		return
	}
	h.View.Tampil(w, r, file, PageData{Title: judul, Data: data})
}

func (h *LaporanHandler) Laba(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := model.RiwayatFilter{Dari: q.Get("dari"), Sampai: q.Get("sampai")}
	if !tanggalLaporanValid(f.Dari, f.Sampai) {
		http.Error(w, "Rentang tanggal tidak valid", http.StatusBadRequest)
		return
	}
	if v := q.Get("kasir"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Kasir tidak valid", http.StatusBadRequest)
			return
		}
		f.KasirID = id
	}
	kasir, err := h.Kasir.Kasir(r.Context())
	if err != nil {
		gagal(w, err)
		return
	}
	transaksi, total, err := h.Repo.Laba(r.Context(), f)
	if err != nil {
		gagal(w, err)
		return
	}
	data := struct {
		Filter    model.RiwayatFilter
		Kasir     []model.RiwayatKasir
		Transaksi []repository.LabaTransaksi
		Total     repository.AngkaLaba
	}{f, kasir, transaksi, total}
	h.View.Tampil(w, r, "laporan/laba.html", PageData{Title: "Laporan Laba Kotor", Data: data})
}

func (h *LaporanHandler) DetailLaba(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	t, batch, err := h.Repo.DetailLaba(r.Context(), id)
	if errors.Is(err, model.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		gagal(w, err)
		return
	}
	data := struct {
		repository.LabaTransaksi
		Batch []repository.LabaBatch
	}{t, batch}
	h.View.Tampil(w, r, "laporan/laba-detail.html", PageData{Title: "Detail Laba Kotor", Data: data})
}

func rupiahDesimal(nilai string) string {
	bilangan, pecahan, _ := strings.Cut(nilai, ".")
	minus := ""
	if strings.HasPrefix(bilangan, "-") {
		minus, bilangan = "-", bilangan[1:]
	}
	for i := len(bilangan) - 3; i > 0; i -= 3 {
		bilangan = bilangan[:i] + "." + bilangan[i:]
	}
	if pecahan = strings.TrimRight(pecahan, "0"); pecahan != "" {
		bilangan += "," + pecahan
	}
	return "Rp" + minus + bilangan
}
