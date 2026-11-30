package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/twizzcode/apotek-pos/internal/model"
)

// LAPORAN_TEST_DSN must point to an isolated DB loaded with schema.sql and seed.sql only.
func TestLaporanMySQL(t *testing.T) {
	dsn := os.Getenv("LAPORAN_TEST_DSN")
	if dsn == "" {
		t.Skip("set LAPORAN_TEST_DSN to a fresh test database with parseTime=true")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var count int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM penerimaan) + (SELECT COUNT(*) FROM penjualan)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("test needs fresh schema and seed: %d, %v", count, err)
	}
	for _, stmt := range []string{
		`INSERT INTO penerimaan (id, no_faktur, pbf_id, tanggal, user_id) VALUES (1, 'TEST', 1, CURDATE(), 1)`,
		`INSERT INTO penerimaan_item (id, penerimaan_id, obat_satuan_id, qty, harga_beli, subtotal) VALUES
			(1,1,1,5,100,500),(2,1,1,5,200,1000),(3,1,1,1,1,1),(4,1,1,1,1,1),
			(5,1,1,1,1,1),(6,1,1,1,1,1),(7,1,1,1,1,1),(8,1,1,1,1,1)`,
		`INSERT INTO batch (id, penerimaan_item_id, obat_id, no_batch, expired_at, harga_beli_dasar, stok_dasar, stok_awal_dasar) VALUES
			(1,1,1,'ED31',CURDATE()+INTERVAL 31 DAY,95.1234,2,5),
			(2,2,1,'ED90',CURDATE()+INTERVAL 90 DAY,195.4321,3,5),
			(3,3,1,'ED-1',CURDATE()-INTERVAL 1 DAY,1,1,1),(4,4,1,'ED0',CURDATE(),1,1,1),
			(5,5,1,'ED30',CURDATE()+INTERVAL 30 DAY,1,1,1),(6,6,1,'ED91',CURDATE()+INTERVAL 91 DAY,1,1,1),
			(7,7,1,'STOK0',CURDATE()+INTERVAL 8 DAY,1,0,1),(8,8,1,'ED0-B',CURDATE(),1,1,1)`,
		`INSERT INTO penjualan (id,kode,user_id,tanggal,total,bayar,kembali) VALUES
			(1,'TEST-A',2,'2026-01-05 23:59:59',1000,1000,0),(2,'TEST-B',1,'2026-01-06',400,400,0)`,
		`INSERT INTO penjualan_item (id,penjualan_id,obat_id,satuan_id,qty,qty_dasar,harga_jual,subtotal) VALUES
			(1,1,1,1,5,5,200,1000),(2,2,1,1,1,1,400,400)`,
		`INSERT INTO penjualan_item_batch (id,penjualan_item_id,batch_id,qty_dasar,harga_beli_dasar) VALUES
			(1,1,1,3,100.1250),(2,1,2,2,200.2500),(3,2,1,1,100.1250)`,
		`INSERT INTO retur (id,kode,penjualan_id,user_id,tanggal,alasan,total_refund) VALUES
			(1,'RET-1',1,2,'2026-01-06','uji',200),(2,'RET-2',1,2,'2026-01-07','uji',0)`,
		`INSERT INTO retur_item (retur_id,penjualan_item_batch_id,nama_obat,qty_dasar,kondisi,kembali_ke_stok,nilai_refund) VALUES
			(1,1,'Paracetamol',1,'baik',TRUE,200),(2,1,'Paracetamol',1,'rusak',FALSE,0)`,
		`UPDATE obat_satuan SET harga_jual = 9999 WHERE id = 1`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("fixture %s: %v", stmt, err)
		}
	}

	r := LaporanRepo{DB: db}
	ed, err := r.Stok(ctx, FilterStok{}, true)
	if err != nil || len(ed.Batch) != 6 || ed.Kedaluwarsa != 1 || ed.Blokir != 3 || ed.Peringatan != 2 {
		t.Fatalf("kategori ED: %+v, %v", ed, err)
	}
	for i, want := range []string{"ED-1", "ED0", "ED0-B", "ED30", "ED31", "ED90"} {
		if ed.Batch[i].Batch != want {
			t.Fatalf("urutan ED: %+v", ed.Batch)
		}
	}
	peringatan, err := r.Stok(ctx, FilterStok{Kategori: "peringatan", Obat: "ED90"}, true)
	if err != nil || len(peringatan.Batch) != 1 || peringatan.Batch[0].SisaHari != 90 || peringatan.Nilai != "586.2963" {
		t.Fatalf("filter ED: %+v, %v", peringatan, err)
	}
	kosong, err := r.Stok(ctx, FilterStok{Status: "kosong", Obat: "paracetamol"}, false)
	if err != nil || len(kosong.Batch) != 1 || kosong.Batch[0].Batch != "STOK0" {
		t.Fatalf("stok nol: %+v, %v", kosong, err)
	}
	stok, err := r.Stok(ctx, FilterStok{Status: "semua", Obat: "Paracetamol", Dari: ed.Batch[4].ED.Format("2006-01-02"), Sampai: ed.Batch[5].ED.Format("2006-01-02")}, false)
	if err != nil || len(stok.Batch) != 2 || stok.Nilai != "776.5431" {
		t.Fatalf("nilai stok: %+v, %v", stok, err)
	}

	list, total, err := r.Laba(ctx, model.RiwayatFilter{Dari: "2026-01-05", Sampai: "2026-01-05", KasirID: 2})
	if err != nil || len(list) != 1 || list[0].ID != 1 || total.OmzetBersih != "800.0000" || total.HPP != "500.6250" || total.Laba != "299.3750" || total.Margin != "37.42" {
		t.Fatalf("laba transaksi: %+v, %+v, %v", list, total, err)
	}
	_, rekap, err := r.Laba(ctx, model.RiwayatFilter{})
	if err != nil || rekap.OmzetBersih != "1200.0000" || rekap.HPP != "600.7500" || rekap.Laba != "599.2500" {
		t.Fatalf("rekap: %+v, %v", rekap, err)
	}
	_, nihil, err := r.Laba(ctx, model.RiwayatFilter{KasirID: 3})
	if err != nil || nihil.Laba != "0" {
		t.Fatalf("filter kasir: %+v, %v", nihil, err)
	}
	detail, batch, err := r.DetailLaba(ctx, 1)
	if err != nil || detail.AngkaLaba != total || len(batch) != 2 || batch[0].QtyRetur != 2 || batch[0].HPPItem != "700.8750" || batch[0].HPPBersih != "100.1250" || batch[1].HPPBersih != "400.5000" {
		t.Fatalf("rincian laba: %+v, %+v, %v", detail, batch, err)
	}
}
