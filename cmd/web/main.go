package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/twizzcode/apotek-pos/internal/config"
	"github.com/twizzcode/apotek-pos/internal/handler"
	"github.com/twizzcode/apotek-pos/internal/middleware"
	"github.com/twizzcode/apotek-pos/internal/repository"
	"github.com/twizzcode/apotek-pos/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := bukaDB(cfg.DBDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	userRepo := &repository.UserRepo{DB: db}
	userSvc := &service.UserService{Repo: userRepo}
	auth := &middleware.Auth{Repo: userRepo, Secret: []byte(cfg.SessionSecret), Secure: cfg.CookieSecure}
	view := handler.NewRenderer()
	authHandler := &handler.AuthHandler{Svc: userSvc, Auth: auth, View: view}
	dashboard := &handler.DashboardHandler{Repo: &repository.DashboardRepo{DB: db}, View: view}
	users := &handler.UserHandler{Svc: userSvc, View: view}
	pbfSvc := &service.PBFService{Repo: &repository.PBFRepository{DB: db}}
	pbfs := &handler.PBFHandler{Svc: pbfSvc, View: view}
<<<<<<< HEAD
=======
	riwayatRepo := &repository.RiwayatRepo{DB: db}
	laporanH := &handler.LaporanHandler{Repo: &repository.LaporanRepo{DB: db}, Kasir: riwayatRepo, View: view}
>>>>>>> origin/main
	obatRepo := &repository.ObatRepo{DB: db}
	obatSvc := &service.ObatService{Repo: obatRepo}
	obatHandler := &handler.ObatHandler{Svc: obatSvc, View: view}
	opnameH := &handler.OpnameHandler{
		Svc:  &service.OpnameService{Repo: &repository.OpnameRepository{DB: db}},
		View: view,
	}
	returH := &handler.ReturHandler{
		Svc:  &service.ReturService{Repo: &repository.ReturRepository{DB: db}},
		View: view,
	}
	penerimaanH := &handler.PenerimaanHandler{
		Svc:     &service.PenerimaanService{Repo: &repository.PenerimaanRepository{DB: db}},
		PBFSvc:  pbfSvc,
		ObatSvc: obatSvc,
		View:    view,
	}

	kasirH := &handler.PenjualanHandler{
		Svc:  &service.PenjualanService{Obat: obatRepo, Repo: &repository.PenjualanRepo{DB: db}},
		View: view,
	}

	riwayatH := &handler.RiwayatHandler{
		Svc:  &service.RiwayatService{Repo: riwayatRepo},
		View: view,
	}
	laporanH := &handler.LaporanHandler{
		Svc:  &service.LaporanService{Repo: &repository.LaporanRepository{DB: db}},
		View: view,
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /login", authHandler.FormLogin)
	mux.HandleFunc("POST /login", authHandler.Login)
	mux.HandleFunc("GET /daftar", authHandler.FormDaftar)
	mux.Handle("POST /daftar", middleware.SameOrigin(http.HandlerFunc(authHandler.Daftar)))
	mux.HandleFunc("POST /logout", authHandler.Logout)
	mux.Handle("GET /{$}", auth.RequireRole("admin", "apoteker")(http.HandlerFunc(dashboard.Home)))
	mux.Handle("GET /akses-ditolak", auth.RequireLogin(http.HandlerFunc(dashboard.AksesDitolak)))
	mux.Handle("GET /users", auth.RequireRole("admin")(http.HandlerFunc(users.Daftar)))
	mux.Handle("POST /users", auth.RequireRole("admin")(http.HandlerFunc(users.Buat)))
	mux.Handle("POST /users/{id}/status", auth.RequireRole("admin")(http.HandlerFunc(users.Status)))
	mux.Handle("POST /users/{id}/role", auth.RequireRole("admin")(middleware.SameOrigin(http.HandlerFunc(users.Role))))
	mux.Handle("POST /users/{id}/password", auth.RequireRole("admin")(http.HandlerFunc(users.ResetPassword)))

	pos := auth.RequireRole("admin", "apoteker")
	admin := auth.RequireRole("admin")
	// Modul Obat
	mux.Handle("GET /obat", pos(http.HandlerFunc(obatHandler.Daftar)))
	mux.Handle("GET /obat/tambah", admin(http.HandlerFunc(obatHandler.FormTambah)))
	mux.Handle("POST /obat/tambah", admin(http.HandlerFunc(obatHandler.Buat)))
	mux.Handle("GET /obat/{id}", pos(http.HandlerFunc(obatHandler.Detail)))
	mux.Handle("GET /obat/{id}/edit", admin(http.HandlerFunc(obatHandler.FormEdit)))
	mux.Handle("POST /obat/{id}/edit", admin(http.HandlerFunc(obatHandler.Update)))
	mux.Handle("POST /obat/{id}/status", admin(http.HandlerFunc(obatHandler.Status)))
	mux.Handle("POST /obat/{id}/hapus", admin(http.HandlerFunc(obatHandler.Hapus)))
	mux.Handle("GET /pbf", pos(http.HandlerFunc(pbfs.Daftar)))
	mux.Handle("GET /pbf/{id}/edit", admin(http.HandlerFunc(pbfs.Edit)))
	mux.Handle("POST /pbf", admin(http.HandlerFunc(pbfs.Buat)))
	mux.Handle("POST /pbf/{id}", admin(http.HandlerFunc(pbfs.Ubah)))
	mux.Handle("POST /pbf/{id}/status", admin(http.HandlerFunc(pbfs.Status)))
	mux.Handle("GET /penerimaan", pos(http.HandlerFunc(penerimaanH.Daftar)))
	mux.Handle("GET /penerimaan/tambah", pos(http.HandlerFunc(penerimaanH.Form)))
	mux.Handle("POST /penerimaan", pos(http.HandlerFunc(penerimaanH.Simpan)))
	mux.Handle("GET /penerimaan/{id}", pos(http.HandlerFunc(penerimaanH.Detail)))
	mux.Handle("GET /kasir", pos(http.HandlerFunc(kasirH.Kasir)))
	mux.Handle("POST /kasir/hitung", pos(http.HandlerFunc(kasirH.Hitung)))
	mux.Handle("POST /kasir/bayar", pos(http.HandlerFunc(kasirH.Bayar)))
	mux.Handle("GET /penjualan", pos(http.HandlerFunc(riwayatH.Daftar)))
	mux.Handle("GET /penjualan/{id}", pos(http.HandlerFunc(riwayatH.Detail)))
	mux.Handle("GET /penjualan/{id}/struk", pos(http.HandlerFunc(riwayatH.Struk)))
	mux.Handle("GET /retur", pos(http.HandlerFunc(returH.Daftar)))
	mux.Handle("GET /retur/tambah", pos(http.HandlerFunc(returH.Form)))
	mux.Handle("POST /retur", pos(http.HandlerFunc(returH.Simpan)))
	mux.Handle("GET /retur/{id}", pos(http.HandlerFunc(returH.Detail)))
	mux.Handle("GET /opname", pos(http.HandlerFunc(opnameH.Daftar)))
	mux.Handle("GET /opname/tambah", pos(http.HandlerFunc(opnameH.Form)))
	mux.Handle("POST /opname", pos(http.HandlerFunc(opnameH.Simpan)))
	mux.Handle("GET /opname/{id}", pos(http.HandlerFunc(opnameH.Detail)))
	mux.Handle("GET /laporan/stok", pos(http.HandlerFunc(laporanH.Stok)))
	mux.Handle("GET /laporan/kedaluwarsa", pos(http.HandlerFunc(laporanH.Kedaluwarsa)))
	mux.Handle("GET /laporan/laba", admin(http.HandlerFunc(laporanH.Laba)))
<<<<<<< HEAD
=======
	mux.Handle("GET /laporan/laba/{id}", admin(http.HandlerFunc(laporanH.DetailLaba)))

>>>>>>> origin/main
	root := middleware.Logging(middleware.SecurityHeaders(auth.LoadUser(mux)))
	srv := &http.Server{
		Addr: cfg.Addr, Handler: root, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("POS Apotek jalan di http://localhost%s", cfg.Addr)
	log.Fatal(srv.ListenAndServe())
}

func bukaDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	var pingErr error
	for attempt := 1; attempt <= 10; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		pingErr = db.PingContext(ctx)
		cancel()
		if pingErr == nil {
			return db, nil
		}
		log.Printf("menunggu database (%d/10): %v", attempt, pingErr)
		time.Sleep(2 * time.Second)
	}
	db.Close()
	return nil, pingErr
}
