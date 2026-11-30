package model

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

type BatchFEFO struct {
	ID             int64
	ExpiredAt      time.Time
	Stok           int64
	HargaBeliDasar string
}

type AlokasiBatch struct {
	BatchID        int64
	QtyDasar       int64
	HargaBeliDasar string
}

var (
	ErrAlokasiGagal      = errors.New("stok tidak cukup atau qty tidak valid")
	ErrItemTidakTersedia = errors.New("obat atau satuan tidak tersedia")
	ErrBayarKurang       = errors.New("uang bayar kurang")
)

// AlokasiFEFO mengambil stok dari batch yang paling cepat kedaluwarsa.
func AlokasiFEFO(batches []BatchFEFO, qty int64) ([]AlokasiBatch, error) {
	if qty <= 0 {
		return nil, ErrAlokasiGagal
	}

	urut := slices.Clone(batches)
	slices.SortFunc(urut, func(a, b BatchFEFO) int {
		return cmp.Or(a.ExpiredAt.Compare(b.ExpiredAt), cmp.Compare(a.ID, b.ID))
	})

	var hasil []AlokasiBatch
	for _, b := range urut {
		ambil := min(b.Stok, qty)
		if ambil <= 0 {
			continue
		}
		hasil = append(hasil, AlokasiBatch{b.ID, ambil, b.HargaBeliDasar})
		qty -= ambil
		if qty == 0 {
			return hasil, nil
		}
	}

	return nil, ErrAlokasiGagal
}
