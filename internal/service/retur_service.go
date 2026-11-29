package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type returRepository interface {
	Daftar(context.Context, model.ReturFilter) ([]model.Retur, error)
	ByID(context.Context, int64) (model.Retur, []model.ReturItem, error)
	CariPenjualan(context.Context, string) (model.PenjualanRetur, error)
	Buat(context.Context, model.ReturInput) (int64, error)
}

type ReturService struct{ Repo returRepository }

func (s *ReturService) Daftar(ctx context.Context, dari, sampai, kode string) ([]model.Retur, error) {
	f := model.ReturFilter{Kode: strings.TrimSpace(kode)}
	if dari = strings.TrimSpace(dari); dari != "" {
		t, err := time.ParseInLocation(layoutTanggal, dari, time.Local)
		if err != nil {
			return nil, &ValidasiError{"Tanggal \"dari\" tidak valid"}
		}
		f.Dari = &t
	}
	if sampai = strings.TrimSpace(sampai); sampai != "" {
		t, err := time.ParseInLocation(layoutTanggal, sampai, time.Local)
		if err != nil {
			return nil, &ValidasiError{"Tanggal \"sampai\" tidak valid"}
		}
		batas := t.AddDate(0, 0, 1)
		f.SampaiSebelum = &batas
	}
	if f.Dari != nil && f.SampaiSebelum != nil && !f.Dari.Before(*f.SampaiSebelum) {
		return nil, &ValidasiError{"Tanggal \"dari\" tidak boleh setelah \"sampai\""}
	}
	return s.Repo.Daftar(ctx, f)
}

func (s *ReturService) ByID(ctx context.Context, id int64) (model.Retur, []model.ReturItem, error) {
	if id <= 0 {
		return model.Retur{}, nil, &ValidasiError{"ID retur tidak valid"}
	}
	return s.Repo.ByID(ctx, id)
}

func (s *ReturService) Cari(ctx context.Context, kode string) (model.PenjualanRetur, error) {
	kode = strings.TrimSpace(kode)
	if kode == "" {
		return model.PenjualanRetur{}, &ValidasiError{"Kode penjualan wajib diisi"}
	}
	return s.Repo.CariPenjualan(ctx, kode)
}

func (s *ReturService) Buat(ctx context.Context, userID, penjualanID int64, alasan string, items []model.ReturItemInput) (int64, error) {
	if userID <= 0 {
		return 0, &ValidasiError{"Pengguna tidak valid"}
	}
	if penjualanID <= 0 {
		return 0, &ValidasiError{"Transaksi tidak valid"}
	}
	alasan = strings.TrimSpace(alasan)
	if alasan == "" {
		return 0, &ValidasiError{"Alasan retur wajib diisi"}
	}
	if len([]rune(alasan)) > 500 {
		return 0, &ValidasiError{"Alasan maksimal 500 karakter"}
	}
	if len(items) == 0 {
		return 0, &ValidasiError{"Pilih minimal satu barang yang dikembalikan"}
	}

	seen := make(map[int64]bool, len(items))
	bersih := make([]model.ReturItemInput, 0, len(items))
	for _, it := range items {
		if it.PIBID <= 0 {
			return 0, &ValidasiError{"Item retur tidak valid"}
		}
		if it.Qty <= 0 {
			return 0, &ValidasiError{"Qty retur harus lebih dari 0"}
		}
		if it.Kondisi != model.KondisiBaik && it.Kondisi != model.KondisiRusak {
			return 0, &ValidasiError{"Kondisi harus baik atau rusak"}
		}
		if seen[it.PIBID] {
			return 0, &ValidasiError{"Item tidak boleh dipilih dua kali"}
		}
		seen[it.PIBID] = true
		bersih = append(bersih, it)
	}

	sort.Slice(bersih, func(i, j int) bool { return bersih[i].PIBID < bersih[j].PIBID })

	id, err := s.Repo.Buat(ctx, model.ReturInput{
		PenjualanID: penjualanID, UserID: userID, Alasan: alasan, Items: bersih,
	})
	if err != nil {
		switch {
		case errors.Is(err, model.ErrQtyRetur):
			return 0, &ValidasiError{err.Error()}
		case errors.Is(err, model.ErrItemRetur):
			return 0, &ValidasiError{"Item tidak termasuk transaksi ini"}
		case errors.Is(err, model.ErrNotFound):
			return 0, &ValidasiError{"Transaksi tidak ditemukan"}
		}
		return 0, err
	}
	return id, nil
}
