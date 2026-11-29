package model

import (
	"errors"
	"time"
)

var (
	ErrQtyRetur  = errors.New("qty retur melebihi sisa yang dapat diretur")
	ErrItemRetur = errors.New("item tidak termasuk transaksi ini")
)

const (
	KondisiBaik  = "baik"
	KondisiRusak = "rusak"
)

type Retur struct {
	ID            int64
	Kode          string
	Tanggal       time.Time
	PenjualanID   int64
	KodePenjualan string
	UserID        int64
	Petugas       string
	Alasan        string
	TotalRefund   int64
	JumlahItem    int
}

type ReturItem struct {
	ID            int64
	NamaObat      string
	NoBatch       string
	Satuan        string
	QtyDasar      int
	Kondisi       string
	KembaliKeStok bool
	NilaiRefund   int64
}

type BarisRetur struct {
	PIBID        int64
	NamaObat     string
	Satuan       string
	NoBatch      string
	ExpiredAt    time.Time
	Terjual      int
	SudahRetur   int
	SubtotalItem int64
	QtyItem      int
}

func (b BarisRetur) Sisa() int {
	if s := b.Terjual - b.SudahRetur; s > 0 {
		return s
	}
	return 0
}

func (b BarisRetur) MaksRefund() int64 { return HitungRefund(b.SubtotalItem, b.QtyItem, b.Sisa()) }

type PenjualanRetur struct {
	ID      int64
	Kode    string
	Tanggal time.Time
	Petugas string
	Total   int64
	Baris   []BarisRetur
}

type ReturItemInput struct {
	PIBID   int64
	Qty     int
	Kondisi string
}

type ReturInput struct {
	PenjualanID int64
	UserID      int64
	Alasan      string
	Items       []ReturItemInput
}

type ReturFilter struct {
	Dari          *time.Time
	SampaiSebelum *time.Time
	Kode          string
}

func HitungRefund(subtotal int64, qtyItem, qty int) int64 {
	if qtyItem <= 0 || qty <= 0 {
		return 0
	}
	return subtotal * int64(qty) / int64(qtyItem)
}

func BolehRestock(kondisi string, expiredAt, hariIni time.Time) bool {
	return kondisi == KondisiBaik && !expiredAt.Before(hariIni)
}
