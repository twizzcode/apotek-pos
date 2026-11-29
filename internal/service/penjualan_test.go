package service

import (
	"context"
	"testing"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type katalogKasirPalsu []model.Obat

func (k katalogKasirPalsu) Katalog(context.Context, string) ([]model.Obat, error) {
	return k, nil
}

func TestHitungKeranjang(t *testing.T) {
	svc := &PenjualanService{Obat: katalogKasirPalsu{{
		ID:        1,
		Nama:      "Paracetamol",
		StokLayak: 25,
		Satuan: []model.ObatSatuan{
			{ID: 1, Nama: "Tablet", Isi: 1, HargaJual: 1000},
			{ID: 2, Nama: "Strip", Isi: 10, HargaJual: 9000},
		},
	}}}
	strip := func(qty int64) model.ItemKeranjang {
		return model.ItemKeranjang{ObatID: 1, ObatSatuanID: 2, Qty: qty}
	}

	hasil, err := svc.Hitung(context.Background(), []model.ItemKeranjang{strip(2)})
	if err != nil {
		t.Fatal(err)
	}
	if hasil.Total != 18000 || hasil.Baris[0].QtyDasar != 20 {
		t.Fatalf("hasil salah: %+v", hasil)
	}

	salah := map[string][]model.ItemKeranjang{
		"qty nol":           {strip(0)},
		"qty negatif":       {strip(-1)},
		"stok kurang":       {strip(3)},
		"gabungan melebihi": {strip(2), {ObatID: 1, ObatSatuanID: 1, Qty: 6}},
		"obat tidak ada":    {{ObatID: 9, ObatSatuanID: 2, Qty: 1}},
	}
	for nama, items := range salah {
		if _, err := svc.Hitung(context.Background(), items); err == nil {
			t.Errorf("%s: harusnya error", nama)
		}
	}
}
