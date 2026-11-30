package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type LaporanRepository struct {
	DB *sql.DB
}

const batchSelect = `
SELECT b.id, o.nama, b.no_batch,
       DATE_FORMAT(b.expired_at, '%Y-%m-%d'),
       DATEDIFF(b.expired_at, CURDATE()),
       b.stok_dasar, s.nama,
       CAST(ROUND(b.harga_beli_dasar, 0) AS SIGNED),
       CAST(ROUND(b.stok_dasar * b.harga_beli_dasar, 0) AS SIGNED)
FROM batch b
JOIN obat o   ON o.id = b.obat_id
JOIN satuan s ON s.id = o.satuan_dasar_id`

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// Stok: stok per batch dengan filter nama obat/batch, status stok, dan batas ED.
func (r *LaporanRepository) Stok(ctx context.Context, f model.StokFilter) ([]model.BatchLaporan, error) {
	q := batchSelect + ` WHERE 1=1`
	var args []any

	switch f.Status {
	case "semua":
	case "kosong":
		q += ` AND b.stok_dasar = 0`
	default:
		q += ` AND b.stok_dasar > 0`
	}
	if f.Cari != "" {
		like := "%" + escapeLike(f.Cari) + "%"
		q += ` AND (o.nama LIKE ? OR b.no_batch LIKE ?)`
		args = append(args, like, like)
	}
	if f.EDSampai != nil {
		q += ` AND b.expired_at <= ?`
		args = append(args, f.EDSampai.Format("2006-01-02"))
	}
	q += ` ORDER BY o.nama, b.expired_at, b.id`
	return r.queryBatch(ctx, q, args...)
}

// Kedaluwarsa: batch ber-stok yang sudah lewat ED atau sisa <= 90 hari.
func (r *LaporanRepository) Kedaluwarsa(ctx context.Context, cari string) ([]model.BatchLaporan, error) {
	q := batchSelect + `
WHERE b.stok_dasar > 0
  AND b.expired_at <= DATE_ADD(CURDATE(), INTERVAL 90 DAY)`
	var args []any
	if cari != "" {
		like := "%" + escapeLike(cari) + "%"
		q += ` AND (o.nama LIKE ? OR b.no_batch LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY b.expired_at, b.id`
	return r.queryBatch(ctx, q, args...)
}

func (r *LaporanRepository) queryBatch(ctx context.Context, q string, args ...any) ([]model.BatchLaporan, error) {
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query batch laporan: %w", err)
	}
	defer rows.Close()

	var out []model.BatchLaporan
	for rows.Next() {
		var b model.BatchLaporan
		var ed string
		if err := rows.Scan(&b.BatchID, &b.Obat, &b.NoBatch, &ed, &b.SisaHari,
			&b.StokDasar, &b.Satuan, &b.HPPDasar, &b.NilaiStok); err != nil {
			return nil, fmt.Errorf("scan batch laporan: %w", err)
		}
		t, err := time.Parse("2006-01-02", ed)
		if err != nil {
			return nil, fmt.Errorf("parse tanggal ED: %w", err)
		}
		b.ExpiredAt = t
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca batch laporan: %w", err)
	}
	return out, nil
}

// Laba: satu baris per transaksi pada rentang [dari, sampaiEksklusif).
// kasirID == 0 berarti semua kasir.
// Memakai snapshot transaksi: penjualan.total dan penjualan_item_batch.harga_beli_dasar.
func (r *LaporanRepository) Laba(ctx context.Context, dari, sampaiEksklusif time.Time, kasirID int64) ([]model.LabaBaris, error) {
	q := `
SELECT p.id, p.kode, DATE_FORMAT(p.tanggal, '%Y-%m-%d'), u.nama,
       p.total,
       CAST(COALESCE(rt.refund, 0) AS SIGNED),
       CAST(ROUND(COALESCE(h.hpp, 0), 0) AS SIGNED),
       CAST(ROUND(COALESCE(rt.hpp_retur, 0), 0) AS SIGNED)
FROM penjualan p
JOIN users u ON u.id = p.user_id
LEFT JOIN (
    SELECT pji.penjualan_id,
           SUM(pib.qty_dasar * pib.harga_beli_dasar) AS hpp
    FROM penjualan_item pji
    JOIN penjualan_item_batch pib ON pib.penjualan_item_id = pji.id
    GROUP BY pji.penjualan_id
) h ON h.penjualan_id = p.id
LEFT JOIN (
    SELECT pji.penjualan_id,
           SUM(ri.nilai_refund)                      AS refund,
           SUM(ri.qty_dasar * pib.harga_beli_dasar)  AS hpp_retur
    FROM retur_item ri
    JOIN penjualan_item_batch pib ON pib.id = ri.penjualan_item_batch_id
    JOIN penjualan_item pji       ON pji.id = pib.penjualan_item_id
    GROUP BY pji.penjualan_id
) rt ON rt.penjualan_id = p.id
WHERE p.tanggal >= ? AND p.tanggal < ?`
	args := []any{dari.Format("2006-01-02"), sampaiEksklusif.Format("2006-01-02")}
	if kasirID > 0 {
		q += ` AND p.user_id = ?`
		args = append(args, kasirID)
	}
	q += ` ORDER BY p.tanggal DESC, p.id DESC`

	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query laba: %w", err)
	}
	defer rows.Close()

	var out []model.LabaBaris
	for rows.Next() {
		var b model.LabaBaris
		var tgl string
		if err := rows.Scan(&b.PenjualanID, &b.Kode, &tgl, &b.Kasir,
			&b.Omzet, &b.Retur, &b.HPP, &b.HPPRetur); err != nil {
			return nil, fmt.Errorf("scan laba: %w", err)
		}
		t, err := time.Parse("2006-01-02", tgl)
		if err != nil {
			return nil, fmt.Errorf("parse tanggal penjualan: %w", err)
		}
		b.Tanggal = t
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca laba: %w", err)
	}
	return out, nil
}

// DaftarKasir untuk dropdown filter laporan laba.
func (r *LaporanRepository) DaftarKasir(ctx context.Context) ([]model.KasirOpsi, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT id, nama FROM users WHERE role IN ('admin','apoteker') ORDER BY nama`)
	if err != nil {
		return nil, fmt.Errorf("query kasir: %w", err)
	}
	defer rows.Close()

	var out []model.KasirOpsi
	for rows.Next() {
		var k model.KasirOpsi
		if err := rows.Scan(&k.ID, &k.Nama); err != nil {
			return nil, fmt.Errorf("scan kasir: %w", err)
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca kasir: %w", err)
	}
	return out, nil
}
