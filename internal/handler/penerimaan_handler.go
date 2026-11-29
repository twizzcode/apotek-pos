package handler

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/twizzcode/apotek-pos/internal/middleware"
	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/service"
)

type PenerimaanHandler struct {
	Svc     *service.PenerimaanService
	PBFSvc  *service.PBFService
	ObatSvc *service.ObatService
	View    *Renderer
}

const penerimaanTanggalLayout = "2006-01-02"

type PenerimaanListData struct {
	Daftar       []model.Penerimaan
	Dari, Sampai string
	Query        string
}

type PenerimaanFormRow struct {
	ObatID, ObatSatuanID string
	Qty, HargaBeli       string
	NoBatch, ExpiredAt   string
}

type PenerimaanFormData struct {
	PBFs                     []model.PBF
	Obat                     []model.Obat
	NoFaktur, PBFID, Tanggal string
	Items                    []PenerimaanFormRow
}

func (h *PenerimaanHandler) Daftar(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	data := PenerimaanListData{
		Dari: query.Get("dari"), Sampai: query.Get("sampai"),
		Query: query.Get("q"), Daftar: []model.Penerimaan{},
	}
	daftar, err := h.Svc.Daftar(r.Context(), data.Dari, data.Sampai, data.Query)
	if err != nil {
		var validasi *service.ValidasiError
		if errors.As(err, &validasi) {
			w.WriteHeader(http.StatusBadRequest)
			h.View.Tampil(w, r, "penerimaan/list.html", PageData{
				Title: "Penerimaan", Error: validasi.Error(), Data: data,
			})
			return
		}
		penerimaanGagal(w, err)
		return
	}
	data.Daftar = daftar
	h.View.Tampil(w, r, "penerimaan/list.html", PageData{
		Title: "Penerimaan", Pesan: query.Get("pesan"), Data: data,
	})
}

func (h *PenerimaanHandler) Form(w http.ResponseWriter, r *http.Request) {
	h.tampilForm(w, r, http.StatusOK, PenerimaanFormData{
		Tanggal: time.Now().Format(penerimaanTanggalLayout),
		Items:   []PenerimaanFormRow{{Qty: "1"}},
	}, "")
}

func (h *PenerimaanHandler) Simpan(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Form tidak valid", http.StatusBadRequest)
		return
	}

	form := PenerimaanFormData{
		NoFaktur: r.PostFormValue("no_faktur"),
		PBFID:    r.PostFormValue("pbf_id"),
		Tanggal:  r.PostFormValue("tanggal"),
	}
	fields := [][]string{
		r.PostForm["obat_id"], r.PostForm["obat_satuan_id"], r.PostForm["qty"],
		r.PostForm["harga_beli"], r.PostForm["no_batch"], r.PostForm["expired_at"],
	}
	itemCount := 0
	for _, field := range fields {
		if len(field) > itemCount {
			itemCount = len(field)
		}
	}

	input := model.PenerimaanInput{
		NoFaktur: form.NoFaktur,
		Tanggal:  parsePenerimaanDate(form.Tanggal),
		Items:    make([]model.PenerimaanItemInput, 0, itemCount),
	}
	if id, err := strconv.ParseInt(form.PBFID, 10, 64); err == nil {
		input.PBFID = id
	}
	user, _ := middleware.User(r)
	input.UserID = user.ID

	for i := 0; i < itemCount; i++ {
		row := PenerimaanFormRow{
			ObatID: fieldAt(fields[0], i), ObatSatuanID: fieldAt(fields[1], i),
			Qty: fieldAt(fields[2], i), HargaBeli: fieldAt(fields[3], i),
			NoBatch: fieldAt(fields[4], i), ExpiredAt: fieldAt(fields[5], i),
		}
		form.Items = append(form.Items, row)
		if !allPenerimaanFieldsHaveRow(fields, i) {
			h.tampilForm(w, r, http.StatusBadRequest, form, "Data item penerimaan tidak lengkap")
			return
		}
		obatID, err1 := strconv.ParseInt(row.ObatID, 10, 64)
		satuanID, err2 := strconv.ParseInt(row.ObatSatuanID, 10, 64)
		qty, err3 := strconv.ParseInt(row.Qty, 10, 64)
		harga, err4 := strconv.ParseInt(row.HargaBeli, 10, 64)
		expiredAt := parsePenerimaanDate(row.ExpiredAt)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || expiredAt.IsZero() {
			h.tampilForm(w, r, http.StatusBadRequest, form, "Data item penerimaan tidak valid")
			return
		}
		input.Items = append(input.Items, model.PenerimaanItemInput{
			ObatID: obatID, ObatSatuanID: satuanID, Qty: qty,
			HargaBeli: harga, NoBatch: row.NoBatch, ExpiredAt: expiredAt,
		})
	}

	id, err := h.Svc.Buat(r.Context(), input)
	if err != nil {
		var validasi *service.ValidasiError
		if errors.As(err, &validasi) {
			h.tampilForm(w, r, http.StatusBadRequest, form, validasi.Error())
			return
		}
		penerimaanGagal(w, err)
		return
	}
	http.Redirect(w, r, "/penerimaan/"+strconv.FormatInt(id, 10)+"?pesan="+url.QueryEscape("Penerimaan berhasil disimpan"), http.StatusSeeOther)
}

func (h *PenerimaanHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID penerimaan tidak valid", http.StatusBadRequest)
		return
	}
	penerimaan, err := h.Svc.ByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		penerimaanGagal(w, err)
		return
	}
	h.View.Tampil(w, r, "penerimaan/detail.html", PageData{
		Title: penerimaan.NoFaktur, Pesan: r.URL.Query().Get("pesan"), Data: penerimaan,
	})
}

func (h *PenerimaanHandler) tampilForm(w http.ResponseWriter, r *http.Request, status int, data PenerimaanFormData, pesanError string) {
	pbfs, err := h.PBFSvc.DaftarAktif(r.Context())
	if err != nil {
		penerimaanGagal(w, err)
		return
	}
	obat, err := h.ObatSvc.Daftar(r.Context(), "", "aktif")
	if err != nil {
		penerimaanGagal(w, err)
		return
	}
	data.PBFs, data.Obat = pbfs, obat
	if data.Items == nil {
		data.Items = []PenerimaanFormRow{{Qty: "1"}}
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	h.View.Tampil(w, r, "penerimaan/form.html", PageData{
		Title: "Penerimaan Baru", Error: pesanError, Data: data,
	})
}

func parsePenerimaanDate(value string) time.Time {
	tanggal, err := time.ParseInLocation(penerimaanTanggalLayout, value, time.Local)
	if err != nil {
		return time.Time{}
	}
	return tanggal
}

func fieldAt(values []string, index int) string {
	if index >= len(values) {
		return ""
	}
	return values[index]
}

func allPenerimaanFieldsHaveRow(fields [][]string, index int) bool {
	for _, field := range fields {
		if index >= len(field) {
			return false
		}
	}
	return true
}

func penerimaanGagal(w http.ResponseWriter, err error) {
	log.Printf("penerimaan: %v", err)
	http.Error(w, "Terjadi kesalahan pada server", http.StatusInternalServerError)
}
