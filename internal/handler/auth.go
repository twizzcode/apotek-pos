package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/twizzcode/apotek-pos/internal/middleware"
	"github.com/twizzcode/apotek-pos/internal/service"
)

type AuthHandler struct {
	Svc  *service.UserService
	Auth *middleware.Auth
	View *Renderer
}

func (h *AuthHandler) FormLogin(w http.ResponseWriter, r *http.Request) {
	if u, ok := middleware.User(r); ok {
		h.redirectMasuk(w, r, u.Role)
		return
	}
	page := PageData{Title: "Masuk"}
	if r.URL.Query().Get("daftar") == "berhasil" {
		page.Pesan = "Pendaftaran berhasil. Silakan masuk. Akses POS menunggu perubahan role oleh admin."
	}
	h.View.Tampil(w, r, "login.html", page)
}

func (h *AuthHandler) FormDaftar(w http.ResponseWriter, r *http.Request) {
	if u, ok := middleware.User(r); ok {
		h.redirectMasuk(w, r, u.Role)
		return
	}
	h.View.Tampil(w, r, "daftar.html", PageData{Title: "Daftar"})
}

func (h *AuthHandler) Daftar(w http.ResponseWriter, r *http.Request) {
	if u, ok := middleware.User(r); ok {
		h.redirectMasuk(w, r, u.Role)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Form tidak valid", http.StatusBadRequest)
		return
	}
	data := struct{ Nama, Username string }{r.PostForm.Get("nama"), r.PostForm.Get("username")}
	password := r.PostForm.Get("password")
	var err error
	if password != r.PostForm.Get("konfirmasi_password") {
		err = &service.ValidasiError{Pesan: "Konfirmasi password harus sama"}
	} else {
		err = h.Svc.Buat(r.Context(), data.Nama, data.Username, password, "user")
	}
	if err != nil {
		var validasi *service.ValidasiError
		if !errors.As(err, &validasi) {
			gagal(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		h.View.Tampil(w, r, "daftar.html", PageData{Title: "Daftar", Error: validasi.Error(), Data: data})
		return
	}
	http.Redirect(w, r, "/login?daftar=berhasil", http.StatusSeeOther)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	u, err := h.Svc.Login(r.Context(), r.FormValue("username"), r.FormValue("password"))
	if errors.Is(err, service.ErrLogin) {
		h.View.Tampil(w, r, "login.html", PageData{Title: "Masuk", Error: err.Error()})
		return
	}
	if err != nil {
		log.Printf("login: %v", err)
		http.Error(w, "Terjadi kesalahan pada server", http.StatusInternalServerError)
		return
	}
	h.Auth.SetSession(w, u.ID)
	h.redirectMasuk(w, r, u.Role)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.Auth.ClearSession(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *AuthHandler) redirectMasuk(w http.ResponseWriter, r *http.Request, role string) {
	if role == "admin" || role == "apoteker" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/akses-ditolak", http.StatusSeeOther)
}
