package service

import (
	"context"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/twizzcode/apotek-pos/internal/model"
)

type penerimaanRepoFake struct {
	input     model.PenerimaanInput
	called    bool
	createID  int64
	createErr error
}

func (f *penerimaanRepoFake) Daftar(context.Context, model.PenerimaanFilter) ([]model.Penerimaan, error) {
	return nil, nil
}

func (f *penerimaanRepoFake) ByID(context.Context, int64) (model.Penerimaan, error) {
	return model.Penerimaan{}, nil
}

func (f *penerimaanRepoFake) Buat(_ context.Context, input model.PenerimaanInput) (int64, error) {
	f.called = true
	f.input = input
	return f.createID, f.createErr
}

func TestPenerimaanServiceBuatHitungSubtotalDanTotal(t *testing.T) {
	repo := &penerimaanRepoFake{createID: 17}
	tanggal := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	input := model.PenerimaanInput{
		NoFaktur: "  INV-001  ", PBFID: 1, UserID: 2, Tanggal: tanggal,
		Total: 1, // Nilai dari klien tidak dipakai.
		Items: []model.PenerimaanItemInput{
			{ObatID: 1, ObatSatuanID: 10, Qty: 2, HargaBeli: 65000, NoBatch: " BOX-1 ", ExpiredAt: tanggal.AddDate(1, 0, 0)},
			{ObatID: 2, ObatSatuanID: 20, Qty: 3, HargaBeli: 12000, NoBatch: "STRIP-1", ExpiredAt: tanggal.AddDate(1, 0, 0)},
		},
	}

	id, err := (&PenerimaanService{Repo: repo}).Buat(context.Background(), input)
	if err != nil {
		t.Fatalf("Buat() error = %v", err)
	}
	if id != 17 || !repo.called {
		t.Fatalf("repository tidak menerima transaksi: id=%d called=%t", id, repo.called)
	}
	if repo.input.NoFaktur != "INV-001" || repo.input.Total != 166000 || repo.input.Items[0].Subtotal != 130000 ||
		repo.input.Items[1].Subtotal != 36000 || repo.input.Items[0].NoBatch != "BOX-1" {
		t.Fatalf("nilai server-side tidak sesuai: %+v", repo.input)
	}
}

func TestPenerimaanServiceBuatMenolakInputTidakValid(t *testing.T) {
	tanggal := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	item := model.PenerimaanItemInput{
		ObatID: 1, ObatSatuanID: 1, Qty: 1, HargaBeli: 100,
		NoBatch: "B-1", ExpiredAt: tanggal.AddDate(1, 0, 0),
	}
	valid := model.PenerimaanInput{
		NoFaktur: "INV-1", PBFID: 1, UserID: 1, Tanggal: tanggal,
		Items: []model.PenerimaanItemInput{item},
	}
	cases := map[string]func(*model.PenerimaanInput){
		"nomor faktur kosong": func(in *model.PenerimaanInput) { in.NoFaktur = "  " },
		"PBF kosong":          func(in *model.PenerimaanInput) { in.PBFID = 0 },
		"tanggal kosong":      func(in *model.PenerimaanInput) { in.Tanggal = time.Time{} },
		"tanpa item":          func(in *model.PenerimaanInput) { in.Items = nil },
		"qty nol":             func(in *model.PenerimaanInput) { in.Items[0].Qty = 0 },
		"harga negatif":       func(in *model.PenerimaanInput) { in.Items[0].HargaBeli = -1 },
		"batch kosong":        func(in *model.PenerimaanInput) { in.Items[0].NoBatch = " " },
		"ED sebelum penerimaan": func(in *model.PenerimaanInput) {
			in.Items[0].ExpiredAt = tanggal
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &penerimaanRepoFake{}
			input := valid
			input.Items = append([]model.PenerimaanItemInput(nil), valid.Items...)
			mutate(&input)
			if _, err := (&PenerimaanService{Repo: repo}).Buat(context.Background(), input); err == nil {
				t.Fatal("Buat() seharusnya menolak input")
			} else if _, ok := err.(*ValidasiError); !ok {
				t.Fatalf("error = %T (%v), ingin ValidasiError", err, err)
			}
			if repo.called {
				t.Fatal("repository tidak boleh dipanggil untuk input invalid")
			}
		})
	}
}

func TestPenerimaanServiceDaftarValidasiRentangTanggal(t *testing.T) {
	repo := &penerimaanRepoFake{}
	_, err := (&PenerimaanService{Repo: repo}).Daftar(context.Background(), "2026-11-21", "2026-11-20", "")
	if _, ok := err.(*ValidasiError); !ok {
		t.Fatalf("error = %v, ingin ValidasiError", err)
	}
	if repo.called {
		t.Fatal("repository tidak boleh dipanggil untuk rentang tanggal invalid")
	}
}

func TestPenerimaanServiceBuatMenerjemahkanDuplikasiFaktur(t *testing.T) {
	input := model.PenerimaanInput{
		NoFaktur: "INV-1", PBFID: 1, UserID: 1,
		Tanggal: time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local),
		Items: []model.PenerimaanItemInput{{
			ObatID: 1, ObatSatuanID: 1, Qty: 1, HargaBeli: 10,
			NoBatch: "B-1", ExpiredAt: time.Date(2027, 11, 20, 0, 0, 0, 0, time.Local),
		}},
	}
	for _, duplicateErr := range []error{
		model.ErrNoFakturDuplikat,
		&mysql.MySQLError{Number: 1062},
	} {
		repo := &penerimaanRepoFake{createErr: duplicateErr}
		if _, err := (&PenerimaanService{Repo: repo}).Buat(context.Background(), input); err == nil {
			t.Fatal("Buat() seharusnya menolak nomor faktur duplikat")
		} else if _, ok := err.(*ValidasiError); !ok {
			t.Fatalf("error = %T (%v), ingin ValidasiError", err, err)
		}
	}
}
