package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type RiwayatRepo struct {
	DB *sql.DB
}

const pilihTransaksi = `
	SELECT p.id, p.kode, p.tanggal, u.nama,
		(SELECT COUNT(*) FROM penjualan_item i WHERE i.penjualan_id = p.id),
		p.total, p.bayar, p.kembali
	FROM penjualan p
	JOIN users u ON u.id = p.user_id`

func scanTransaksi(row interface{ Scan(...any) error }) (model.RiwayatTransaksi, error) {
	var t model.RiwayatTransaksi
	err := row.Scan(&t.ID, &t.Kode, &t.Tanggal, &t.Kasir, &t.JumlahItem, &t.Total, &t.Bayar, &t.Kembali)
	return t, err
}

func (r *RiwayatRepo) Daftar(ctx context.Context, f model.RiwayatFilter) ([]model.RiwayatTransaksi, error) {
	query := pilihTransaksi + " WHERE 1=1"
	var args []any
	if f.Dari != "" {
		query += " AND p.tanggal >= ?"
		args = append(args, f.Dari)
	}
	if f.Sampai != "" {
		query += " AND p.tanggal < DATE_ADD(?, INTERVAL 1 DAY)"
		args = append(args, f.Sampai)
	}
	if f.KasirID > 0 {
		query += " AND p.user_id = ?"
		args = append(args, f.KasirID)
	}
	if f.Kode != "" {
		query += " AND p.kode LIKE ?"
		args = append(args, "%"+f.Kode+"%")
	}

	rows, err := r.DB.QueryContext(ctx, query+" ORDER BY p.tanggal DESC, p.id DESC", args...)
	if err != nil {
		return nil, fmt.Errorf("daftar penjualan: %w", err)
	}
	defer rows.Close()

	var hasil []model.RiwayatTransaksi
	for rows.Next() {
		t, err := scanTransaksi(rows)
		if err != nil {
			return nil, fmt.Errorf("scan penjualan: %w", err)
		}
		hasil = append(hasil, t)
	}
	return hasil, rows.Err()
}

func (r *RiwayatRepo) Kasir(ctx context.Context) ([]model.RiwayatKasir, error) {
	rows, err := r.DB.QueryContext(ctx,
		"SELECT id, nama FROM users WHERE role IN ('admin', 'apoteker') ORDER BY nama")
	if err != nil {
		return nil, fmt.Errorf("daftar kasir: %w", err)
	}
	defer rows.Close()

	var hasil []model.RiwayatKasir
	for rows.Next() {
		var k model.RiwayatKasir
		if err := rows.Scan(&k.ID, &k.Nama); err != nil {
			return nil, fmt.Errorf("scan kasir: %w", err)
		}
		hasil = append(hasil, k)
	}
	return hasil, rows.Err()
}

func (r *RiwayatRepo) Detail(ctx context.Context, id int64) (model.RiwayatTransaksi, error) {
	t, err := scanTransaksi(r.DB.QueryRowContext(ctx, pilihTransaksi+" WHERE p.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, model.ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("detail penjualan: %w", err)
	}

	rows, err := r.DB.QueryContext(ctx, `
		SELECT i.id, o.nama, s.nama, sd.nama, i.qty, i.harga_jual, i.subtotal,
			b.no_batch, a.qty_dasar
		FROM penjualan_item i
		JOIN obat o ON o.id = i.obat_id
		JOIN satuan s ON s.id = i.satuan_id
		JOIN satuan sd ON sd.id = o.satuan_dasar_id
		JOIN penjualan_item_batch a ON a.penjualan_item_id = i.id
		JOIN batch b ON b.id = a.batch_id
		WHERE i.penjualan_id = ?
		ORDER BY i.id, a.id`, id)
	if err != nil {
		return t, fmt.Errorf("item penjualan: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item model.RiwayatItem
		var b model.RiwayatBatch
		if err := rows.Scan(&item.ID, &item.Obat, &item.Satuan, &item.SatuanDasar,
			&item.Qty, &item.Harga, &item.Subtotal, &b.NoBatch, &b.QtyDasar); err != nil {
			return t, fmt.Errorf("scan item penjualan: %w", err)
		}
		// Satu item bisa punya banyak batch.
		if n := len(t.Items); n == 0 || t.Items[n-1].ID != item.ID {
			t.Items = append(t.Items, item)
		}
		akhir := &t.Items[len(t.Items)-1]
		akhir.Batch = append(akhir.Batch, b)
	}
	return t, rows.Err()
}