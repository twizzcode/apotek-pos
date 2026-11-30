package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/service"
)

type LaporanHandler struct {
	Svc  *service.LaporanService
	View *Renderer
}

// render adalah SATU-SATUNYA tempat yang bergantung pada API renderer Yafi.
// Sesuaikan dengan handler/render.go jika signature-nya berbeda.
func (h *LaporanHandler) render(w http.ResponseWriter, r *http.Request, name, title string, data any) {
	h.View.Tampil(w, r, name, PageData{Title: title, Data: data})
}

// ---------- helper format tampilan ----------

var bulanID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func lapTanggal(t time.Time) string {
	return strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func lapAngka(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func lapRupiah(n int64) string {
	if n < 0 {
		return "-Rp" + lapAngka(-n)
	}
	return "Rp" + lapAngka(n)
}

func lapPersen(f float64) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', 2, 64), ".", ",", 1) + "%"
}

func badgeED(k model.KategoriED) (label, class string) {
	switch k {
	case model.LapEDKedaluwarsa:
		return "Kedaluwarsa", "badge badge-danger"
	case model.LapEDBlokir:
		return "Blokir jual", "badge badge-warning"
	case model.LapEDPeringatan:
		return "Peringatan", "badge badge-info"
	default:
		return "Layak jual", "badge"
	}
}

func kelasSisaHari(sisa int) string {
	switch {
	case sisa < 0:
		return "text-danger"
	case sisa <= model.LapBatasBlokirHari:
		return "text-warning"
	default:
		return ""
	}
}

// ---------- view data ----------

type BarisStokView struct {
	Obat        string
	Batch       string
	ED          string
	Stok        string
	HPP         string
	Nilai       string
	Status      string
	StatusClass string
}

type StokView struct {
	Error      string
	Cari       string
	Status     string
	EDSampai   string
	TotalBatch string
	TotalUnit  string
	TotalNilai string
	Rows       []BarisStokView
}

type BarisEDView struct {
	Kategori      string
	KategoriClass string
	Obat          string
	Batch         string
	ED            string
	Sisa          string
	SisaClass     string
	Stok          string
	Nilai         string
}

type KedaluwarsaView struct {
	Error             string
	Kategori          string
	Cari              string
	JumlahKedaluwarsa int
	JumlahBlokir      int
	JumlahPeringatan  int
	Rows              []BarisEDView
}

type BarisLabaView struct {
	ID      int64
	Kode    string
	Tanggal string
	Kasir   string
	Omzet   string
	Retur   string
	HPP     string
	Laba    string
	Margin  string
}

type KasirOpsiView struct {
	ID       int64
	Nama     string
	Selected bool
}

type LabaView struct {
	Error       string
	Dari        string
	Sampai      string
	Kasir       []KasirOpsiView
	OmzetBersih string
	HPP         string
	Laba        string
	Margin      string
	Rows        []BarisLabaView
}

// ---------- handler ----------

func (h *LaporanHandler) Stok(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := model.StokFilter{Cari: q.Get("cari"), Status: q.Get("status")}
	v := StokView{EDSampai: q.Get("ed_sampai")}

	if v.EDSampai != "" {
		if t, err := time.Parse("2006-01-02", v.EDSampai); err == nil {
			f.EDSampai = &t
		} else {
			v.Error = "Format tanggal ED tidak valid"
			v.EDSampai = ""
		}
	}

	lap, err := h.Svc.Stok(r.Context(), f)
	if err != nil {
		gagal(w, err)
		return
	}
	v.Cari = strings.TrimSpace(f.Cari)
	v.Status = lap.Status
	v.TotalBatch = lapAngka(int64(lap.TotalBatch))
	v.TotalUnit = lapAngka(lap.TotalUnit)
	v.TotalNilai = lapRupiah(lap.TotalNilai)
	for _, b := range lap.Baris {
		label, class := badgeED(b.Kategori)
		if b.StokDasar == 0 {
			label, class = "Kosong", "badge"
		}
		v.Rows = append(v.Rows, BarisStokView{
			Obat:        b.Obat,
			Batch:       b.NoBatch,
			ED:          lapTanggal(b.ExpiredAt),
			Stok:        lapAngka(b.StokDasar) + " " + b.Satuan,
			HPP:         lapRupiah(b.HPPDasar),
			Nilai:       lapRupiah(b.NilaiStok),
			Status:      label,
			StatusClass: class,
		})
	}
	h.render(w, r, "laporan/stok.html", "Laporan Stok", v)
}

func (h *LaporanHandler) Kedaluwarsa(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lap, err := h.Svc.Kedaluwarsa(r.Context(), q.Get("kategori"), q.Get("cari"))
	if err != nil {
		gagal(w, err)
		return
	}
	v := KedaluwarsaView{
		Kategori:          lap.Kategori,
		Cari:              strings.TrimSpace(q.Get("cari")),
		JumlahKedaluwarsa: lap.JumlahKedaluwarsa,
		JumlahBlokir:      lap.JumlahBlokir,
		JumlahPeringatan:  lap.JumlahPeringatan,
	}
	for _, b := range lap.Baris {
		label, class := badgeED(b.Kategori)
		v.Rows = append(v.Rows, BarisEDView{
			Kategori:      label,
			KategoriClass: class,
			Obat:          b.Obat,
			Batch:         b.NoBatch,
			ED:            lapTanggal(b.ExpiredAt),
			Sisa:          strconv.Itoa(b.SisaHari),
			SisaClass:     kelasSisaHari(b.SisaHari),
			Stok:          lapAngka(b.StokDasar) + " " + b.Satuan,
			Nilai:         lapRupiah(b.NilaiStok),
		})
	}
	h.render(w, r, "laporan/kedaluwarsa.html", "Laporan Kedaluwarsa", v)
}

func (h *LaporanHandler) Laba(w http.ResponseWriter, r *http.Request) {
	const layout = "2006-01-02"
	q := r.URL.Query()
	now := time.Now()
	dari := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	sampai := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	v := LabaView{}
	if s := q.Get("dari"); s != "" {
		if t, err := time.Parse(layout, s); err == nil {
			dari = t
		} else {
			v.Error = "Format tanggal awal tidak valid"
		}
	}
	if s := q.Get("sampai"); s != "" {
		if t, err := time.Parse(layout, s); err == nil {
			sampai = t
		} else {
			v.Error = "Format tanggal akhir tidak valid"
		}
	}
	kasirID, _ := strconv.ParseInt(q.Get("kasir"), 10, 64)
	if kasirID < 0 {
		kasirID = 0
	}
	v.Dari, v.Sampai = dari.Format(layout), sampai.Format(layout)

	kasir, err := h.Svc.DaftarKasir(r.Context())
	if err != nil {
		gagal(w, err)
		return
	}
	for _, k := range kasir {
		v.Kasir = append(v.Kasir, KasirOpsiView{ID: k.ID, Nama: k.Nama, Selected: k.ID == kasirID})
	}

	lap, err := h.Svc.Laba(r.Context(), dari, sampai, kasirID)
	if err != nil {
		if !errors.Is(err, service.ErrRentangTanggal) {
			gagal(w, err)
			return
		}
		v.Error = err.Error()
		lap = &model.LabaLaporan{}
	}
	v.OmzetBersih = lapRupiah(lap.OmzetBersih)
	v.HPP = lapRupiah(lap.HPPBersih)
	v.Laba = lapRupiah(lap.Laba)
	v.Margin = lapPersen(lap.Margin)
	for _, b := range lap.Baris {
		v.Rows = append(v.Rows, BarisLabaView{
			ID:      b.PenjualanID,
			Kode:    b.Kode,
			Tanggal: lapTanggal(b.Tanggal),
			Kasir:   b.Kasir,
			Omzet:   lapRupiah(b.Omzet),
			Retur:   lapRupiah(b.Retur),
			HPP:     lapRupiah(b.HPPBersih),
			Laba:    lapRupiah(b.Laba),
			Margin:  lapPersen(b.Margin),
		})
	}
	h.render(w, r, "laporan/laba.html", "Laporan Laba Kotor", v)
}
