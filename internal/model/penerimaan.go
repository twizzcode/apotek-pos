package model

import (
	"errors"
	"time"
)

var (
	ErrPBFNonaktif        = errors.New("PBF tidak ditemukan atau nonaktif")
	ErrNoFakturDuplikat   = errors.New("nomor faktur sudah digunakan")
	ErrObatSatuanInvalid  = errors.New("obat atau satuan tidak ditemukan atau nonaktif")
	ErrObatSatuanMismatch = errors.New("satuan tidak sesuai dengan obat")
	ErrKonversiPenerimaan = errors.New("konversi penerimaan tidak valid")
)

type Penerimaan struct {
	ID         int64
	NoFaktur   string
	PBFID      int64
	PBF        string
	Tanggal    time.Time
	UserID     int64
	Petugas    string
	Total      int64
	CreatedAt  time.Time
	JumlahItem int
	Items      []PenerimaanItem
}

type PenerimaanItem struct {
	ID             int64
	ObatID         int64
	NamaObat       string
	ObatSatuanID   int64
	SatuanID       int64
	NamaSatuan     string
	SatuanDasar    string
	Isi            int64
	Qty            int64
	HargaBeli      int64
	Subtotal       int64
	NoBatch        string
	ExpiredAt      time.Time
	StokAwalDasar  int64
	HargaBeliDasar string
}

type PenerimaanItemInput struct {
	ObatID       int64
	ObatSatuanID int64
	Qty          int64
	HargaBeli    int64
	Subtotal     int64
	NoBatch      string
	ExpiredAt    time.Time
}

type PenerimaanInput struct {
	NoFaktur string
	PBFID    int64
	Tanggal  time.Time
	UserID   int64
	Total    int64
	Items    []PenerimaanItemInput
}

type PenerimaanFilter struct {
	Dari   *time.Time
	Sampai *time.Time
	Query  string
}
