package model

import (
	"testing"
	"time"
)

func TestAlokasiFEFO(t *testing.T) {
	tgl := func(bulan time.Month) time.Time {
		return time.Date(2027, bulan, 1, 0, 0, 0, 0, time.UTC)
	}
	batches := []BatchFEFO{
		{ID: 2, ExpiredAt: tgl(time.June), Stok: 10},
		{ID: 1, ExpiredAt: tgl(time.March), Stok: 4},
	}

	hasil, err := AlokasiFEFO(batches, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(hasil) != 2 ||
		hasil[0].BatchID != 1 || hasil[0].QtyDasar != 4 ||
		hasil[1].BatchID != 2 || hasil[1].QtyDasar != 2 {
		t.Fatalf("alokasi salah: %+v", hasil)
	}

	for _, qty := range []int64{0, 15} {
		if _, err := AlokasiFEFO(batches, qty); err == nil {
			t.Errorf("qty %d harusnya error", qty)
		}
	}
}
