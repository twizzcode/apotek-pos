package handler

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/twizzcode/apotek-pos/internal/middleware"
	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/service"
)

type ReturHandler struct {
	Svc  *service.ReturService
	View *Renderer
}

type ReturListData struct {
	Daftar             []model.Retur
	Dari, Sampai, Kode string
}

type ReturBarisForm struct {
	model.BarisRetur
	Pilih   bool
	Qty     string
	Kondisi string
}

type ReturFormData struct {
	Kode      string
	Penjualan *model.PenjualanRetur
	Baris     []ReturBarisForm
	Alasan    string
}

type ReturDetailData struct {
	Retur model.Retur
	Items []model.ReturItem
}

func (h *ReturHandler) Daftar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data := ReturListData{Dari: q.Get("dari"), Sampai: q.Get("sampai"), Kode: q.Get("kode"), Daftar: []model.Retur{}}
	page := PageData{Title: "Retur Penjualan", Pesan: q.Get("pesan"), Data: data}

	daftar, err := h.Svc.Daftar(r.Context(), data.Dari, data.Sampai, data.Kode)
	if err != nil {
		if msg, ok := returPesanValidasi(err); ok {
			page.Error = msg
			w.WriteHeader(http.StatusBadRequest)
			h.View.Tampil(w, r, "retur/list.html", page)
			return
		}
		returGagal(w, err)
		return
	}
	data.Daftar = daftar
	page.Data = data
	h.View.Tampil(w, r, "retur/list.html", page)
}

func (h *ReturHandler) Form(w http.ResponseWriter, r *http.Request) {
	h.tampilForm(w, r, http.StatusOK, strings.TrimSpace(r.URL.Query().Get("kode")), "", "", nil)
}

func (h *ReturHandler) Simpan(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Form tidak valid", http.StatusBadRequest)
		return
	}
	user, _ := middleware.User(r)
	kode := strings.TrimSpace(r.PostFormValue("kode"))
	alasan := r.PostFormValue("alasan")
	penjualanID, err := strconv.ParseInt(r.PostFormValue("penjualan_id"), 10, 64)
	if err != nil || penjualanID <= 0 {
		http.Error(w, "Transaksi tidak valid", http.StatusBadRequest)
		return
	}

	input := map[int64]ReturBarisForm{}
	var items []model.ReturItemInput
	errMsg := ""
	for _, raw := range r.PostForm["pilih"] {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Item tidak valid", http.StatusBadRequest)
			return
		}
		qtyStr := strings.TrimSpace(r.PostFormValue("qty_" + raw))
		kondisi := r.PostFormValue("kondisi_" + raw)
		input[id] = ReturBarisForm{Pilih: true, Qty: qtyStr, Kondisi: kondisi}
		n, err := strconv.Atoi(qtyStr)
		if err != nil || n <= 0 {
			errMsg = "Qty retur harus berupa angka lebih dari 0"
			continue
		}
		items = append(items, model.ReturItemInput{PIBID: id, Qty: n, Kondisi: kondisi})
	}
	if errMsg != "" {
		h.tampilForm(w, r, http.StatusBadRequest, kode, alasan, errMsg, input)
		return
	}

	id, err := h.Svc.Buat(r.Context(), user.ID, penjualanID, alasan, items)
	if err != nil {
		if msg, ok := returPesanValidasi(err); ok {
			h.tampilForm(w, r, http.StatusBadRequest, kode, alasan, msg, input)
			return
		}
		returGagal(w, err)
		return
	}
	pesan := url.QueryEscape("Retur berhasil dicatat")
	http.Redirect(w, r, fmt.Sprintf("/retur/%d?pesan=%s", id, pesan), http.StatusSeeOther)
}

func (h *ReturHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID tidak valid", http.StatusBadRequest)
		return
	}
	retur, items, err := h.Svc.ByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			http.Error(w, "Retur tidak ditemukan", http.StatusNotFound)
			return
		}
		returGagal(w, err)
		return
	}
	h.View.Tampil(w, r, "retur/detail.html", PageData{
		Title: "Detail Retur", Pesan: r.URL.Query().Get("pesan"),
		Data: ReturDetailData{Retur: retur, Items: items},
	})
}

func (h *ReturHandler) tampilForm(w http.ResponseWriter, r *http.Request, status int,
	kode, alasan, errMsg string, input map[int64]ReturBarisForm) {
	data := ReturFormData{Kode: kode, Alasan: alasan}
	if kode != "" {
		p, err := h.Svc.Cari(r.Context(), kode)
		switch {
		case err == nil:
			data.Penjualan = &p
			for _, b := range p.Baris {
				bf := ReturBarisForm{BarisRetur: b, Qty: strconv.Itoa(b.Sisa()), Kondisi: model.KondisiBaik}
				if in, ok := input[b.PIBID]; ok {
					bf.Pilih, bf.Qty, bf.Kondisi = in.Pilih, in.Qty, in.Kondisi
				}
				data.Baris = append(data.Baris, bf)
			}
		case errors.Is(err, model.ErrNotFound):
			if errMsg == "" {
				errMsg = "Transaksi dengan kode tersebut tidak ditemukan"
			}
		default:
			if msg, ok := returPesanValidasi(err); ok {
				errMsg = msg
			} else {
				returGagal(w, err)
				return
			}
		}
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	h.View.Tampil(w, r, "retur/form.html", PageData{Title: "Retur Baru", Error: errMsg, Data: data})
}

func returPesanValidasi(err error) (string, bool) {
	var v *service.ValidasiError
	if errors.As(err, &v) {
		return v.Error(), true
	}
	return "", false
}

func returGagal(w http.ResponseWriter, err error) {
	log.Printf("retur: %v", err)
	http.Error(w, "Terjadi kesalahan pada server", http.StatusInternalServerError)
}
