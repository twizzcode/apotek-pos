package repository

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type PenjualanRepo struct {
	DB *sql.DB
}

// Checkout menyimpan penjualan dan mengurangi stok dalam satu transaksi.
func (r *PenjualanRepo) Checkout(ctx context.Context, userID int64, items []model.ItemKeranjang, bayar int64) (int64, error) {
	if len(items) == 0 {
		return 0, model.ErrItemTidakTersedia
	}
	// Urutan kunci selalu sama untuk mengurangi deadlock.
	items = slices.Clone(items)
	slices.SortFunc(items, func(a, b model.ItemKeranjang) int {
		return cmp.Or(cmp.Compare(a.ObatID, b.ObatID), cmp.Compare(a.ObatSatuanID, b.ObatSatuanID))
	})

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mulai checkout: %w", err)
	}
	defer tx.Rollback() // batal otomatis kalau belum Commit

	// Kunci semua obat di keranjang.
	for _, item := range items {
		var id int64
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM obat
			WHERE id = ? AND aktif = TRUE AND deleted_at IS NULL
			FOR UPDATE`, item.ObatID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, model.ErrItemTidakTersedia
		}
		if err != nil {
			return 0, fmt.Errorf("kunci obat: %w", err)
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO penjualan (kode, user_id, total, bayar, kembali)
		VALUES (?, ?, 0, 0, 0)`, fmt.Sprintf("PJ%d", time.Now().UnixNano()), userID)
	if err != nil {
		return 0, fmt.Errorf("simpan penjualan: %w", err)
	}
	penjualanID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("ambil ID penjualan: %w", err)
	}

	var total int64
	for _, item := range items {
		subtotal, err := simpanItem(ctx, tx, penjualanID, item)
		if err != nil {
			return 0, err
		}
		total += subtotal
	}

	if bayar < total {
		return 0, model.ErrBayarKurang
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE penjualan SET total = ?, bayar = ?, kembali = ? WHERE id = ?`,
		total, bayar, bayar-total, penjualanID); err != nil {
		return 0, fmt.Errorf("simpan total: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit checkout: %w", err)
	}
	return penjualanID, nil
}

func simpanItem(ctx context.Context, tx *sql.Tx, penjualanID int64, item model.ItemKeranjang) (int64, error) {
	var satuanID, isi, harga int64
	err := tx.QueryRowContext(ctx, `
		SELECT satuan_id, isi, harga_jual FROM obat_satuan
		WHERE id = ? AND obat_id = ? FOR UPDATE`,
		item.ObatSatuanID, item.ObatID).Scan(&satuanID, &isi, &harga)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrItemTidakTersedia
	}
	if err != nil {
		return 0, fmt.Errorf("baca satuan: %w", err)
	}
	if item.Qty <= 0 || item.Qty > 1_000_000 {
		return 0, model.ErrAlokasiGagal
	}
	qtyDasar := item.Qty * isi

	batches, err := kunciBatch(ctx, tx, item.ObatID)
	if err != nil {
		return 0, err
	}
	alokasi, err := model.AlokasiFEFO(batches, qtyDasar)
	if err != nil {
		return 0, err
	}

	subtotal := item.Qty * harga
	res, err := tx.ExecContext(ctx, `
		INSERT INTO penjualan_item
			(penjualan_id, obat_id, satuan_id, qty, qty_dasar, harga_jual, subtotal)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		penjualanID, item.ObatID, satuanID, item.Qty, qtyDasar, harga, subtotal)
	if err != nil {
		return 0, fmt.Errorf("simpan item: %w", err)
	}
	itemID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("ambil ID item: %w", err)
	}

	for _, a := range alokasi {
		if _, err := tx.ExecContext(ctx,
			"UPDATE batch SET stok_dasar = stok_dasar - ? WHERE id = ?",
			a.QtyDasar, a.BatchID); err != nil {
			return 0, fmt.Errorf("kurangi stok: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO penjualan_item_batch
				(penjualan_item_id, batch_id, qty_dasar, harga_beli_dasar)
			VALUES (?, ?, ?, ?)`,
			itemID, a.BatchID, a.QtyDasar, a.HargaBeliDasar); err != nil {
			return 0, fmt.Errorf("simpan alokasi: %w", err)
		}
	}
	return subtotal, nil
}

// kunciBatch mengunci batch layak jual, urut dari yang paling cepat kedaluwarsa.
func kunciBatch(ctx context.Context, tx *sql.Tx, obatID int64) ([]model.BatchFEFO, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, expired_at, stok_dasar, harga_beli_dasar FROM batch
		WHERE obat_id = ? AND stok_dasar > 0
			AND expired_at > DATE_ADD(CURDATE(), INTERVAL 30 DAY)
		ORDER BY expired_at ASC, id ASC
		FOR UPDATE`, obatID)
	if err != nil {
		return nil, fmt.Errorf("kunci batch: %w", err)
	}
	defer rows.Close()

	var hasil []model.BatchFEFO
	for rows.Next() {
		var b model.BatchFEFO
		if err := rows.Scan(&b.ID, &b.ExpiredAt, &b.Stok, &b.HargaBeliDasar); err != nil {
			return nil, fmt.Errorf("scan batch: %w", err)
		}
		hasil = append(hasil, b)
	}
	return hasil, rows.Err()
}
