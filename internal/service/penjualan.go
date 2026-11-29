package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type KatalogKasir interface {
	Katalog(ctx context.Context, pencarian string) ([]model.Obat, error)
}

type PenjualanService struct {
	Obat KatalogKasir
}

// Cari menampilkan obat yang bisa dijual.
func (s *PenjualanService) Cari(ctx context.Context, q string) ([]model.Obat, error) {
	return s.Obat.Katalog(ctx, q)
}

// Hitung memvalidasi keranjang, mengecek stok, dan menghitung total.
func (s *PenjualanService) Hitung(ctx context.Context, items []model.ItemKeranjang) (model.Keranjang, error) {
	var hasil model.Keranjang

	daftar, err := s.Obat.Katalog(ctx, "")
	if err != nil {
		return hasil, fmt.Errorf("hitung keranjang: %w", err)
	}

	terpakai := make(map[int64]int64) // stok dasar yang sudah dipesan per obat

	for _, item := range items {
		if item.Qty <= 0 {
			return model.Keranjang{}, errors.New("qty harus lebih dari 0")
		}

		ketemu := false
		for _, o := range daftar {
			if int64(o.ID) != item.ObatID {
				continue
			}
			for _, sat := range o.Satuan {
				if int64(sat.ID) != item.ObatSatuanID {
					continue
				}
				isi := int64(sat.Isi)
				sisa := int64(o.StokLayak) - terpakai[item.ObatID]
				if item.Qty > sisa/isi {
					return model.Keranjang{}, fmt.Errorf("stok %s tidak cukup", o.Nama)
				}

				qtyDasar := item.Qty * isi
				harga := int64(sat.HargaJual)
				terpakai[item.ObatID] += qtyDasar

				hasil.Baris = append(hasil.Baris, model.BarisKeranjang{
					ItemKeranjang: item,
					Nama:          o.Nama,
					Satuan:        sat.Nama,
					QtyDasar:      qtyDasar,
					Harga:         harga,
					Subtotal:      harga * item.Qty,
				})
				hasil.Total += harga * item.Qty
				ketemu = true
			}
		}

		if !ketemu {
			return model.Keranjang{}, errors.New("obat atau satuan tidak tersedia")
		}
	}

	return hasil, nil
}
