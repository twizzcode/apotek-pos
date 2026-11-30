package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

// ponytail: laporan menampilkan semua hasil filter untuk cetak; tambah paginasi jika volume meningkat.
type LaporanRepo struct{ DB *sql.DB }

type FilterStok struct{ Obat, Status, Dari, Sampai, Kategori string }

type StokBatch struct {
	Obat, Batch, Satuan, HPP, Nilai, Kategori string
	ED                                        time.Time
	Stok, SisaHari                            int64
}

type LaporanStok struct {
	FilterStok
	Batch                           []StokBatch
	Nilai                           string
	Kedaluwarsa, Blokir, Peringatan int64
}

func (r *LaporanRepo) Stok(ctx context.Context, f FilterStok, ed bool) (LaporanStok, error) {
	hasil := LaporanStok{FilterStok: f, Nilai: "0"}
	query := `WITH stok AS (
		SELECT o.nama AS obat, b.no_batch, s.nama AS satuan, b.expired_at, b.stok_dasar, b.harga_beli_dasar,
			b.stok_dasar * b.harga_beli_dasar AS nilai, DATEDIFF(b.expired_at, CURDATE()) AS sisa,
			CASE WHEN b.expired_at < CURDATE() THEN 'kedaluwarsa'
				WHEN b.expired_at <= DATE_ADD(CURDATE(), INTERVAL 30 DAY) THEN 'blokir'
				WHEN b.expired_at <= DATE_ADD(CURDATE(), INTERVAL 90 DAY) THEN 'peringatan'
				ELSE 'normal' END AS kategori
		FROM batch b JOIN obat o ON o.id = b.obat_id JOIN satuan s ON s.id = o.satuan_dasar_id
		WHERE 1=1`
	var args []any
	if f.Obat != "" {
		query += " AND (LOCATE(?, o.nama) > 0"
		args = append(args, f.Obat)
		if ed {
			query += " OR LOCATE(?, b.no_batch) > 0"
			args = append(args, f.Obat)
		}
		query += ")"
	}
	if ed || f.Status == "tersedia" {
		query += " AND b.stok_dasar > 0"
	} else if f.Status == "kosong" {
		query += " AND b.stok_dasar = 0"
	}
	if f.Dari != "" {
		query += " AND b.expired_at >= ?"
		args = append(args, f.Dari)
	}
	if f.Sampai != "" {
		query += " AND b.expired_at <= ?"
		args = append(args, f.Sampai)
	}
	if ed {
		query += " AND b.expired_at <= DATE_ADD(CURDATE(), INTERVAL 90 DAY)"
	}
	query += `) SELECT obat, no_batch, satuan, expired_at, stok_dasar, harga_beli_dasar,
		nilai, sisa, kategori, SUM(nilai) OVER () FROM stok`
	if f.Kategori != "" {
		query += " WHERE kategori = ?"
		args = append(args, f.Kategori)
	}
	if ed {
		query += " ORDER BY expired_at, obat, no_batch"
	} else {
		query += " ORDER BY obat, expired_at, no_batch"
	}
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return hasil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b StokBatch
		if err := rows.Scan(&b.Obat, &b.Batch, &b.Satuan, &b.ED, &b.Stok, &b.HPP, &b.Nilai, &b.SisaHari, &b.Kategori, &hasil.Nilai); err != nil {
			return hasil, err
		}
		switch b.Kategori {
		case "kedaluwarsa":
			hasil.Kedaluwarsa++
		case "blokir":
			hasil.Blokir++
		case "peringatan":
			hasil.Peringatan++
		}
		hasil.Batch = append(hasil.Batch, b)
	}
	return hasil, rows.Err()
}

type AngkaLaba struct{ Omzet, Refund, OmzetBersih, HPP, Laba, Margin string }

type LabaTransaksi struct {
	ID          int64
	Kode, Kasir string
	Tanggal     time.Time
	AngkaLaba
}

type LabaBatch struct {
	ItemID, Qty, QtyRetur                                                        int64
	Obat, Batch, Satuan, OmzetItem, RefundItem, HPPItem, HPPItemBersih, LabaItem string
	HPPDasar, HPP, HPPBersih, Refund                                             string
}

// Filter mengikuti tanggal penjualan; semua retur untuk penjualan terpilih ikut dihitung.
// Agregasi per alokasi dulu agar retur berulang tidak menggandakan HPP atau omzet.
const labaCTE = `WITH transaksi AS (
	SELECT p.id, p.kode, p.tanggal, p.total, u.nama AS kasir
	FROM penjualan p JOIN users u ON u.id = p.user_id WHERE 1=1 %s
), alokasi AS (
	SELECT i.penjualan_id, i.id AS item_id, a.id, a.batch_id, a.qty_dasar, a.harga_beli_dasar,
		COALESCE(SUM(ri.qty_dasar), 0) AS qty_retur, COALESCE(SUM(ri.nilai_refund), 0) AS refund,
		a.qty_dasar * a.harga_beli_dasar AS hpp,
		(a.qty_dasar - COALESCE(SUM(ri.qty_dasar), 0)) * a.harga_beli_dasar AS hpp_bersih
	FROM transaksi t JOIN penjualan_item i ON i.penjualan_id = t.id
	JOIN penjualan_item_batch a ON a.penjualan_item_id = i.id
	LEFT JOIN retur_item ri ON ri.penjualan_item_batch_id = a.id
	GROUP BY i.penjualan_id, i.id, a.id, a.batch_id, a.qty_dasar, a.harga_beli_dasar
)`

const angkaLabaSQL = `omzet, refund, omzet - refund AS omzet_bersih, hpp, omzet - refund - hpp AS laba,
	COALESCE(ROUND(100 * (omzet - refund - hpp) / NULLIF(omzet - refund, 0), 2), 0) AS margin`

func (a *AngkaLaba) targets() []any {
	return []any{&a.Omzet, &a.Refund, &a.OmzetBersih, &a.HPP, &a.Laba, &a.Margin}
}

func (r *LaporanRepo) Laba(ctx context.Context, f model.RiwayatFilter) ([]LabaTransaksi, AngkaLaba, error) {
	var daftar []LabaTransaksi
	total := AngkaLaba{"0", "0", "0", "0", "0", "0"}
	var where string
	var args []any
	if f.Dari != "" {
		where += " AND p.tanggal >= ?"
		args = append(args, f.Dari)
	}
	if f.Sampai != "" {
		where += " AND p.tanggal <= TIMESTAMP(?, '23:59:59')"
		args = append(args, f.Sampai)
	}
	if f.KasirID != 0 {
		where += " AND p.user_id = ?"
		args = append(args, f.KasirID)
	}
	query := fmt.Sprintf(labaCTE, where) + `, ringkas AS (
		SELECT t.id, t.kode, t.tanggal, t.kasir, CAST(t.total AS DECIMAL(24,4)) AS omzet,
			COALESCE(SUM(a.refund), 0) AS refund, COALESCE(SUM(a.hpp_bersih), 0) AS hpp
		FROM transaksi t LEFT JOIN alokasi a ON a.penjualan_id = t.id
		GROUP BY t.id, t.kode, t.tanggal, t.kasir, t.total
	), rekap AS (
		SELECT SUM(omzet) AS omzet, SUM(refund) AS refund, SUM(hpp) AS hpp FROM ringkas
	) SELECT id, kode, tanggal, kasir, ` + angkaLabaSQL + ` FROM ringkas
	UNION ALL SELECT 0, '', NULL, '', ` + angkaLabaSQL + ` FROM rekap WHERE omzet IS NOT NULL
	ORDER BY tanggal DESC, id DESC`
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, total, err
	}
	defer rows.Close()
	for rows.Next() {
		var t LabaTransaksi
		var tanggal sql.NullTime
		if err := rows.Scan(append([]any{&t.ID, &t.Kode, &tanggal, &t.Kasir}, t.AngkaLaba.targets()...)...); err != nil {
			return nil, total, err
		}
		if t.ID == 0 {
			total = t.AngkaLaba
		} else {
			t.Tanggal = tanggal.Time
			daftar = append(daftar, t)
		}
	}
	return daftar, total, rows.Err()
}

func (r *LaporanRepo) DetailLaba(ctx context.Context, id int64) (LabaTransaksi, []LabaBatch, error) {
	query := fmt.Sprintf(labaCTE, "AND p.id = ?") + `, rincian AS (
		SELECT a.*, SUM(a.hpp) OVER item AS hpp_item, SUM(a.hpp_bersih) OVER item AS hpp_item_bersih,
			SUM(a.refund) OVER item AS refund_item
		FROM alokasi a WINDOW item AS (PARTITION BY a.item_id)
	), ringkas AS (
		SELECT CAST(t.total AS DECIMAL(24,4)) AS omzet, COALESCE(SUM(a.refund), 0) AS refund,
			COALESCE(SUM(a.hpp_bersih), 0) AS hpp
		FROM transaksi t LEFT JOIN alokasi a ON a.penjualan_id = t.id GROUP BY t.total
	), angka AS (SELECT ` + angkaLabaSQL + ` FROM ringkas)
	SELECT t.id, t.kode, t.tanggal, t.kasir, angka.*,
		i.id, o.nama, b.no_batch, s.nama, a.qty_dasar, a.qty_retur,
		i.subtotal, a.refund_item, a.hpp_item, a.hpp_item_bersih,
		CAST(i.subtotal AS DECIMAL(24,4)) - a.refund_item - a.hpp_item_bersih,
		a.harga_beli_dasar, a.hpp, a.hpp_bersih, a.refund
	FROM transaksi t CROSS JOIN angka JOIN rincian a ON a.penjualan_id = t.id
	JOIN penjualan_item i ON i.id = a.item_id JOIN obat o ON o.id = i.obat_id
	JOIN batch b ON b.id = a.batch_id JOIN satuan s ON s.id = o.satuan_dasar_id
	ORDER BY i.id, a.id`
	var t LabaTransaksi
	var batch []LabaBatch
	rows, err := r.DB.QueryContext(ctx, query, id)
	if err != nil {
		return t, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b LabaBatch
		targets := append([]any{&t.ID, &t.Kode, &t.Tanggal, &t.Kasir}, t.AngkaLaba.targets()...)
		if err := rows.Scan(append(targets, &b.ItemID, &b.Obat, &b.Batch, &b.Satuan, &b.Qty, &b.QtyRetur,
			&b.OmzetItem, &b.RefundItem, &b.HPPItem, &b.HPPItemBersih, &b.LabaItem,
			&b.HPPDasar, &b.HPP, &b.HPPBersih, &b.Refund)...); err != nil {
			return t, nil, err
		}
		batch = append(batch, b)
	}
	if err := rows.Err(); err != nil {
		return t, nil, err
	}
	if t.ID == 0 {
		return t, nil, model.ErrNotFound
	}
	return t, batch, nil
}
