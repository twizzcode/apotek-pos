package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
	"github.com/twizzcode/apotek-pos/internal/repository"
)

var ErrRentangTanggal = errors.New("rentang tanggal tidak valid: tanggal akhir tidak boleh sebelum tanggal awal dan maksimal 366 hari")

type LaporanService struct {
	Repo *repository.LaporanRepository
}

func (s *LaporanService) Stok(ctx context.Context, f model.StokFilter) (*model.StokLaporan, error) {
	f.Cari = strings.TrimSpace(f.Cari)
	switch f.Status {
	case "semua", "kosong", "tersedia":
	default:
		f.Status = "tersedia"
	}
	baris, err := s.Repo.Stok(ctx, f)
	if err != nil {
		return nil, err
	}
	out := &model.StokLaporan{Baris: baris, Status: f.Status, TotalBatch: len(baris)}
	for i := range baris {
		baris[i].Kategori = model.KategoriDariSisaHari(baris[i].SisaHari)
		out.TotalUnit += baris[i].StokDasar
		out.TotalNilai += baris[i].NilaiStok
	}
	return out, nil
}

func (s *LaporanService) Kedaluwarsa(ctx context.Context, kategori, cari string) (*model.KedaluwarsaLaporan, error) {
	cari = strings.TrimSpace(cari)
	switch kategori {
	case "kedaluwarsa", "blokir", "peringatan":
	default:
		kategori = "semua"
	}
	semua, err := s.Repo.Kedaluwarsa(ctx, cari)
	if err != nil {
		return nil, err
	}
	out := &model.KedaluwarsaLaporan{Kategori: kategori}
	for i := range semua {
		semua[i].Kategori = model.KategoriDariSisaHari(semua[i].SisaHari)
		switch semua[i].Kategori {
		case model.LapEDKedaluwarsa:
			out.JumlahKedaluwarsa++
		case model.LapEDBlokir:
			out.JumlahBlokir++
		case model.LapEDPeringatan:
			out.JumlahPeringatan++
		}
		if kategori == "semua" || string(semua[i].Kategori) == kategori {
			out.Baris = append(out.Baris, semua[i])
		}
	}
	return out, nil
}

// HitungMargin: laba / omzet bersih * 100. Omzet bersih <= 0 menghasilkan 0.
func HitungMargin(laba, omzetBersih int64) float64 {
	if omzetBersih <= 0 {
		return 0
	}
	return float64(laba) / float64(omzetBersih) * 100
}

// hitungBaris melengkapi satu transaksi: HPP bersih, laba kotor, margin (aturan 6.7).
func hitungBaris(b *model.LabaBaris) {
	b.HPPBersih = b.HPP - b.HPPRetur
	b.Laba = b.Omzet - b.Retur - b.HPPBersih
	b.Margin = HitungMargin(b.Laba, b.Omzet-b.Retur)
}

func ringkasLaba(baris []model.LabaBaris) *model.LabaLaporan {
	out := &model.LabaLaporan{Baris: baris}
	for i := range baris {
		hitungBaris(&baris[i])
		out.OmzetBersih += baris[i].Omzet - baris[i].Retur
		out.HPPBersih += baris[i].HPPBersih
		out.Laba += baris[i].Laba
	}
	out.Margin = HitungMargin(out.Laba, out.OmzetBersih)
	return out
}

// Laba: dari dan sampai inklusif (per tanggal). kasirID 0 = semua kasir.
func (s *LaporanService) Laba(ctx context.Context, dari, sampai time.Time, kasirID int64) (*model.LabaLaporan, error) {
	if sampai.Before(dari) || sampai.Sub(dari) > 366*24*time.Hour {
		return nil, ErrRentangTanggal
	}
	if kasirID < 0 {
		kasirID = 0
	}
	baris, err := s.Repo.Laba(ctx, dari, sampai.AddDate(0, 0, 1), kasirID)
	if err != nil {
		return nil, err
	}
	return ringkasLaba(baris), nil
}

func (s *LaporanService) DaftarKasir(ctx context.Context) ([]model.KasirOpsi, error) {
	return s.Repo.DaftarKasir(ctx)
}
