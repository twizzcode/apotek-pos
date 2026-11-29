package model

import (
	"testing"
	"time"
)

func TestHitungRefundProporsional(t *testing.T) {
	kasus := []struct {
		subtotal int64
		qtyItem  int
		qty      int
		want     int64
	}{
		{9000, 10, 4, 3600},
		{9000, 10, 10, 9000},
		{1000, 3, 1, 333},
		{9000, 0, 1, 0},
		{9000, 10, 0, 0},
	}
	for _, k := range kasus {
		if got := HitungRefund(k.subtotal, k.qtyItem, k.qty); got != k.want {
			t.Errorf("HitungRefund(%d,%d,%d) = %d, ingin %d", k.subtotal, k.qtyItem, k.qty, got, k.want)
		}
	}
}

func TestHitungRefundBerulangTidakMelebihiTotal(t *testing.T) {
	var jumlah int64
	for i := 0; i < 3; i++ {
		jumlah += HitungRefund(1000, 3, 1)
	}
	if jumlah > 1000 {
		t.Fatalf("total refund berulang %d melebihi subtotal 1000", jumlah)
	}
}

func TestBolehRestock(t *testing.T) {
	hariIni := time.Date(2026, 11, 28, 0, 0, 0, 0, time.Local)
	besok := hariIni.AddDate(0, 0, 1)
	kemarin := hariIni.AddDate(0, 0, -1)

	if !BolehRestock(KondisiBaik, besok, hariIni) {
		t.Error("baik dan belum kedaluwarsa harus restock")
	}
	if !BolehRestock(KondisiBaik, hariIni, hariIni) {
		t.Error("ED hari ini masih boleh restock")
	}
	if BolehRestock(KondisiBaik, kemarin, hariIni) {
		t.Error("batch kedaluwarsa tidak boleh restock")
	}
	if BolehRestock(KondisiRusak, besok, hariIni) {
		t.Error("kondisi rusak tidak boleh restock")
	}
}
