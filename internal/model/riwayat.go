package model

import (
	"errors"
	"time"
)

var ErrFilterTidakValid = errors.New("filter tidak valid")

type RiwayatFilter struct {
	Dari, Sampai, Kode string
	KasirID            int64
}

type RiwayatTransaksi struct {
	ID                    int64
	Kode, Kasir           string
	Tanggal               time.Time
	JumlahItem            int64
	Total, Bayar, Kembali int64
	Items                 []RiwayatItem
}

type RiwayatItem struct {
	ID                        int64
	Obat, Satuan, SatuanDasar string
	Qty, Harga, Subtotal      int64
	Batch                     []RiwayatBatch
}

type RiwayatBatch struct {
	NoBatch  string
	QtyDasar int64
}

type RiwayatKasir struct {
	ID   int64
	Nama string
}

type RiwayatDaftar struct {
	Filter          RiwayatFilter
	Kasir           []RiwayatKasir
	Transaksi       []RiwayatTransaksi
	Omzet, RataRata int64
}