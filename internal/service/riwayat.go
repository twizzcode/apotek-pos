package service

import (
	"context"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type RiwayatRepo interface {
	Daftar(ctx context.Context, f model.RiwayatFilter) ([]model.RiwayatTransaksi, error)
	Kasir(ctx context.Context) ([]model.RiwayatKasir, error)
	Detail(ctx context.Context, id int64) (model.RiwayatTransaksi, error)
}

type RiwayatService struct {
	Repo RiwayatRepo
}

func (s *RiwayatService) Daftar(ctx context.Context, f model.RiwayatFilter) (model.RiwayatDaftar, error) {
	hasil := model.RiwayatDaftar{Filter: f}
	for _, tgl := range []string{f.Dari, f.Sampai} {
		if tgl == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", tgl); err != nil {
			return hasil, model.ErrFilterTidakValid
		}
	}

	var err error
	if hasil.Kasir, err = s.Repo.Kasir(ctx); err != nil {
		return hasil, err
	}
	if hasil.Transaksi, err = s.Repo.Daftar(ctx, f); err != nil {
		return hasil, err
	}
	for _, t := range hasil.Transaksi {
		hasil.Omzet += t.Total
	}
	if n := int64(len(hasil.Transaksi)); n > 0 {
		hasil.RataRata = hasil.Omzet / n
	}
	return hasil, nil
}

func (s *RiwayatService) Detail(ctx context.Context, id int64) (model.RiwayatTransaksi, error) {
	return s.Repo.Detail(ctx, id)
}