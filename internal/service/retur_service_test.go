package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type returRepoFake struct {
	input   model.ReturInput
	called  bool
	buatErr error
}

func (f *returRepoFake) Daftar(context.Context, model.ReturFilter) ([]model.Retur, error) {
	return nil, nil
}
func (f *returRepoFake) ByID(context.Context, int64) (model.Retur, []model.ReturItem, error) {
	return model.Retur{}, nil, nil
}
func (f *returRepoFake) CariPenjualan(context.Context, string) (model.PenjualanRetur, error) {
	return model.PenjualanRetur{}, nil
}
func (f *returRepoFake) Buat(_ context.Context, in model.ReturInput) (int64, error) {
	f.called = true
	f.input = in
	return 1, f.buatErr
}

func TestReturBuatMenolakInputTidakValid(t *testing.T) {
	ok := model.ReturItemInput{PIBID: 1, Qty: 1, Kondisi: "baik"}
	kasus := map[string]struct {
		alasan string
		items  []model.ReturItemInput
	}{
		"alasan kosong": {"   ", []model.ReturItemInput{ok}},
		"item kosong":   {"salah beli", nil},
		"qty nol":       {"salah beli", []model.ReturItemInput{{PIBID: 1, Qty: 0, Kondisi: "baik"}}},
		"kondisi salah": {"salah beli", []model.ReturItemInput{{PIBID: 1, Qty: 1, Kondisi: "bagus"}}},
		"item ganda":    {"salah beli", []model.ReturItemInput{ok, ok}},
	}
	for nama, k := range kasus {
		repo := &returRepoFake{}
		_, err := (&ReturService{Repo: repo}).Buat(context.Background(), 2, 1, k.alasan, k.items)
		if _, isV := err.(*ValidasiError); !isV {
			t.Errorf("%s: error = %v, ingin ValidasiError", nama, err)
		}
		if repo.called {
			t.Errorf("%s: repository tidak boleh dipanggil", nama)
		}
	}
}

func TestReturBuatMengurutkanItemDanMerapikanAlasan(t *testing.T) {
	repo := &returRepoFake{}
	_, err := (&ReturService{Repo: repo}).Buat(context.Background(), 2, 1, "  resep diganti ",
		[]model.ReturItemInput{{PIBID: 5, Qty: 1, Kondisi: "baik"}, {PIBID: 2, Qty: 3, Kondisi: "rusak"}})
	if err != nil {
		t.Fatalf("Buat() error = %v", err)
	}
	if repo.input.Items[0].PIBID != 2 || repo.input.Items[1].PIBID != 5 {
		t.Errorf("item tidak terurut: %+v", repo.input.Items)
	}
	if repo.input.Alasan != "resep diganti" {
		t.Errorf("alasan tidak dirapikan: %q", repo.input.Alasan)
	}
}

func TestReturBuatMemetakanQtyMelebihi(t *testing.T) {
	repo := &returRepoFake{buatErr: fmt.Errorf("Paracetamol batch PCT-A1 (sisa 6): %w", model.ErrQtyRetur)}
	_, err := (&ReturService{Repo: repo}).Buat(context.Background(), 2, 1, "salah beli",
		[]model.ReturItemInput{{PIBID: 1, Qty: 7, Kondisi: "baik"}})
	if _, ok := err.(*ValidasiError); !ok {
		t.Fatalf("error = %v, ingin ValidasiError", err)
	}
}
