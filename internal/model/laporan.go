package model

import "time"

type KategoriED string

const (
	LapEDNormal      KategoriED = "normal"
	LapEDPeringatan  KategoriED = "peringatan"
	LapEDBlokir      KategoriED = "blokir"
	LapEDKedaluwarsa KategoriED = "kedaluwarsa"

	LapBatasBlokirHari     = 30
	LapBatasPeringatanHari = 90
)

// KategoriDariSisaHari menerapkan aturan 6.8 panduan.
func KategoriDariSisaHari(sisa int) KategoriED {
	switch {
	case sisa < 0:
		return LapEDKedaluwarsa
	case sisa <= LapBatasBlokirHari:
		return LapEDBlokir
	case sisa <= LapBatasPeringatanHari:
		return LapEDPeringatan
	default:
		return LapEDNormal
	}
}

type BatchLaporan struct {
	BatchID   int64
	Obat      string
	NoBatch   string
	ExpiredAt time.Time
	SisaHari  int
	StokDasar int64
	Satuan    string
	HPPDasar  int64 // dibulatkan, hanya untuk tampilan
	NilaiStok int64 // ROUND(stok * HPP) dihitung di SQL
	Kategori  KategoriED
}

type StokFilter struct {
	Cari     string
	Status   string // tersedia | semua | kosong
	EDSampai *time.Time
}

type StokLaporan struct {
	Baris      []BatchLaporan
	Status     string
	TotalBatch int
	TotalUnit  int64
	TotalNilai int64
}

type KedaluwarsaLaporan struct {
	Baris             []BatchLaporan
	Kategori          string // semua | kedaluwarsa | blokir | peringatan
	JumlahKedaluwarsa int
	JumlahBlokir      int
	JumlahPeringatan  int
}

type LabaBaris struct {
	PenjualanID int64
	Kode        string
	Tanggal     time.Time
	Kasir       string
	Omzet       int64 // penjualan.total
	Retur       int64 // SUM(retur_item.nilai_refund)
	HPP         int64 // HPP kotor transaksi
	HPPRetur    int64 // HPP dari batch yang diretur
	HPPBersih   int64
	Laba        int64
	Margin      float64 // persen terhadap omzet bersih
}

type LabaLaporan struct {
	Baris       []LabaBaris
	OmzetBersih int64
	HPPBersih   int64
	Laba        int64
	Margin      float64
}

type KasirOpsi struct {
	ID   int64
	Nama string
}
