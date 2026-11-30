package service

import (
	"math"
	"testing"

	"github.com/twizzcode/apotek-pos/internal/model"
)

func TestKategoriDariSisaHari(t *testing.T) {
	cases := map[int]model.KategoriED{
		-11: model.LapEDKedaluwarsa,
		-1:  model.LapEDKedaluwarsa,
		0:   model.LapEDBlokir,
		30:  model.LapEDBlokir,
		31:  model.LapEDPeringatan,
		90:  model.LapEDPeringatan,
		91:  model.LapEDNormal,
	}
	for sisa, want := range cases {
		if got := model.KategoriDariSisaHari(sisa); got != want {
			t.Errorf("sisa=%d got %s want %s", sisa, got, want)
		}
	}
}

func TestHitungBaris_DenganRetur(t *testing.T) {
	// Contoh dari prototype: omzet 45.000, retur 9.000, HPP bersih 24.800.
	b := model.LabaBaris{Omzet: 45000, Retur: 9000, HPP: 30800, HPPRetur: 6000}
	hitungBaris(&b)
	if b.HPPBersih != 24800 {
		t.Errorf("HPP bersih = %d, want 24800", b.HPPBersih)
	}
	if b.Laba != 11200 {
		t.Errorf("laba = %d, want 11200", b.Laba)
	}
	if math.Abs(b.Margin-31.11) > 0.01 {
		t.Errorf("margin = %.2f, want 31.11", b.Margin)
	}
}

func TestHitungBaris_TanpaRetur(t *testing.T) {
	b := model.LabaBaris{Omzet: 58000, HPP: 40625}
	hitungBaris(&b)
	if b.Laba != 17375 {
		t.Errorf("laba = %d, want 17375", b.Laba)
	}
}

func TestRingkasLaba(t *testing.T) {
	r := ringkasLaba([]model.LabaBaris{
		{Omzet: 58000, HPP: 40625},
		{Omzet: 45000, Retur: 9000, HPP: 30800, HPPRetur: 6000},
	})
	if r.OmzetBersih != 94000 || r.HPPBersih != 65425 || r.Laba != 28575 {
		t.Errorf("ringkasan salah: %+v", r)
	}
}

func TestHitungMargin_OmzetNol(t *testing.T) {
	if HitungMargin(100, 0) != 0 {
		t.Error("margin omzet nol harus 0")
	}
}
