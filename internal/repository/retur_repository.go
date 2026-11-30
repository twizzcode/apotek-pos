package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type ReturRepository struct{ DB *sql.DB }

func (r *ReturRepository) Daftar(ctx context.Context, f model.ReturFilter) ([]model.Retur, error) {
	query := `SELECT r.id, r.kode, r.tanggal, p.kode, u.nama, COUNT(ri.id), r.total_refund
		FROM retur r
		JOIN penjualan p ON p.id = r.penjualan_id
		JOIN users u ON u.id = r.user_id
		LEFT JOIN retur_item ri ON ri.retur_id = r.id
		WHERE 1 = 1`
	args := []any{}
	if f.Dari != nil {
		query += " AND r.tanggal >= ?"
		args = append(args, *f.Dari)
	}
	if f.SampaiSebelum != nil {
		query += " AND r.tanggal < ?"
		args = append(args, *f.SampaiSebelum)
	}
	if f.Kode != "" {
		query += " AND (r.kode LIKE ? OR p.kode LIKE ?)"
		args = append(args, "%"+f.Kode+"%", "%"+f.Kode+"%")
	}
	query += " GROUP BY r.id, r.kode, r.tanggal, p.kode, u.nama, r.total_refund ORDER BY r.tanggal DESC, r.id DESC"

	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar retur: %w", err)
	}
	defer rows.Close()

	daftar := make([]model.Retur, 0)
	for rows.Next() {
		var x model.Retur
		if err := rows.Scan(&x.ID, &x.Kode, &x.Tanggal, &x.KodePenjualan, &x.Petugas, &x.JumlahItem, &x.TotalRefund); err != nil {
			return nil, fmt.Errorf("scan retur: %w", err)
		}
		daftar = append(daftar, x)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca daftar retur: %w", err)
	}
	return daftar, nil
}

func (r *ReturRepository) ByID(ctx context.Context, id int64) (model.Retur, []model.ReturItem, error) {
	var x model.Retur
	err := r.DB.QueryRowContext(ctx,
		`SELECT r.id, r.kode, r.tanggal, r.penjualan_id, p.kode, r.user_id, u.nama, r.alasan, r.total_refund
		 FROM retur r
		 JOIN penjualan p ON p.id = r.penjualan_id
		 JOIN users u ON u.id = r.user_id
		 WHERE r.id = ?`, id).
		Scan(&x.ID, &x.Kode, &x.Tanggal, &x.PenjualanID, &x.KodePenjualan, &x.UserID, &x.Petugas, &x.Alasan, &x.TotalRefund)
	if errors.Is(err, sql.ErrNoRows) {
		return x, nil, model.ErrNotFound
	}
	if err != nil {
		return x, nil, fmt.Errorf("cari retur: %w", err)
	}

	rows, err := r.DB.QueryContext(ctx,
		`SELECT ri.id, ri.nama_obat, s.nama, b.no_batch, ri.qty_dasar, ri.kondisi, ri.kembali_ke_stok, ri.nilai_refund
		 FROM retur_item ri
		 JOIN penjualan_item_batch pib ON pib.id = ri.penjualan_item_batch_id
		 JOIN penjualan_item pi ON pi.id = pib.penjualan_item_id
		 JOIN obat o ON o.id = pi.obat_id
		 JOIN satuan s ON s.id = o.satuan_dasar_id
		 JOIN batch b ON b.id = pib.batch_id
		 WHERE ri.retur_id = ?
		 ORDER BY ri.id`, id)
	if err != nil {
		return x, nil, fmt.Errorf("daftar item retur: %w", err)
	}
	defer rows.Close()

	items := make([]model.ReturItem, 0)
	for rows.Next() {
		var it model.ReturItem
		if err := rows.Scan(&it.ID, &it.NamaObat, &it.Satuan, &it.NoBatch, &it.QtyDasar,
			&it.Kondisi, &it.KembaliKeStok, &it.NilaiRefund); err != nil {
			return x, nil, fmt.Errorf("scan item retur: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return x, nil, fmt.Errorf("baca item retur: %w", err)
	}
	return x, items, nil
}

// CariPenjualan mengambil penjualan berdasarkan kode beserta alokasi batch dan jumlah yang sudah diretur.
func (r *ReturRepository) CariPenjualan(ctx context.Context, kode string) (model.PenjualanRetur, error) {
	var p model.PenjualanRetur
	err := r.DB.QueryRowContext(ctx,
		`SELECT p.id, p.kode, p.tanggal, u.nama, p.total
		 FROM penjualan p JOIN users u ON u.id = p.user_id
		 WHERE p.kode = ?`, kode).
		Scan(&p.ID, &p.Kode, &p.Tanggal, &p.Petugas, &p.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return p, model.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("cari penjualan: %w", err)
	}

	rows, err := r.DB.QueryContext(ctx,
		`SELECT pib.id, o.nama, s.nama, b.no_batch, b.expired_at, pib.qty_dasar,
		        COALESCE((SELECT SUM(ri.qty_dasar) FROM retur_item ri WHERE ri.penjualan_item_batch_id = pib.id), 0),
		        pi.subtotal, pi.qty_dasar
		 FROM penjualan_item_batch pib
		 JOIN penjualan_item pi ON pi.id = pib.penjualan_item_id
		 JOIN obat o ON o.id = pi.obat_id
		 JOIN satuan s ON s.id = o.satuan_dasar_id
		 JOIN batch b ON b.id = pib.batch_id
		 WHERE pi.penjualan_id = ?
		 ORDER BY pib.id`, p.ID)
	if err != nil {
		return p, fmt.Errorf("daftar alokasi penjualan: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var b model.BarisRetur
		if err := rows.Scan(&b.PIBID, &b.NamaObat, &b.Satuan, &b.NoBatch, &b.ExpiredAt,
			&b.Terjual, &b.SudahRetur, &b.SubtotalItem, &b.QtyItem); err != nil {
			return p, fmt.Errorf("scan alokasi penjualan: %w", err)
		}
		p.Baris = append(p.Baris, b)
	}
	if err := rows.Err(); err != nil {
		return p, fmt.Errorf("baca alokasi penjualan: %w", err)
	}
	return p, nil
}

type returHitung struct {
	item     model.ReturItemInput
	batchID  int64
	namaObat string
	restock  bool
	refund   int64
}

func (r *ReturRepository) Buat(ctx context.Context, in model.ReturInput) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return 0, fmt.Errorf("mulai transaksi retur: %w", err)
	}
	defer tx.Rollback()

	var pid int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM penjualan WHERE id = ?", in.PenjualanID).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("cek penjualan: %w", err)
	}

	now := time.Now()
	hariIni := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	hasil := make([]returHitung, 0, len(in.Items))
	var total int64
	for _, it := range in.Items {
		var (
			terjual, qtyItem     int
			batchID, penjualanID int64
			subtotal             int64
			expired              time.Time
			noBatch, namaObat    string
		)
		err := tx.QueryRowContext(ctx,
			`SELECT pib.qty_dasar, pib.batch_id, pi.penjualan_id, pi.subtotal, pi.qty_dasar,
			        b.expired_at, b.no_batch, o.nama
			 FROM penjualan_item_batch pib
			 JOIN penjualan_item pi ON pi.id = pib.penjualan_item_id
			 JOIN batch b ON b.id = pib.batch_id
			 JOIN obat o ON o.id = pi.obat_id
			 WHERE pib.id = ?
			 FOR UPDATE OF pib`, it.PIBID).
			Scan(&terjual, &batchID, &penjualanID, &subtotal, &qtyItem, &expired, &noBatch, &namaObat)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && penjualanID != in.PenjualanID) {
			return 0, model.ErrItemRetur
		}
		if err != nil {
			return 0, fmt.Errorf("kunci alokasi batch: %w", err)
		}

		var sudah int
		if err := tx.QueryRowContext(ctx,
			"SELECT COALESCE(SUM(qty_dasar), 0) FROM retur_item WHERE penjualan_item_batch_id = ?", it.PIBID).
			Scan(&sudah); err != nil {
			return 0, fmt.Errorf("hitung retur sebelumnya: %w", err)
		}
		if it.Qty > terjual-sudah {
			return 0, fmt.Errorf("%s batch %s (sisa %d): %w", namaObat, noBatch, terjual-sudah, model.ErrQtyRetur)
		}

		h := returHitung{
			item:     it,
			batchID:  batchID,
			namaObat: namaObat,
			restock:  model.BolehRestock(it.Kondisi, expired, hariIni),
		}
		if it.Kondisi == model.KondisiBaik {
			h.refund = model.HitungRefund(subtotal, qtyItem, it.Qty)
		}
		total += h.refund
		hasil = append(hasil, h)
	}

	prefix := "RTR-" + now.Format("060102") + "-"
	var urut int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM retur WHERE kode LIKE ?", prefix+"%").Scan(&urut); err != nil {
		return 0, fmt.Errorf("hitung kode retur: %w", err)
	}
	kode := fmt.Sprintf("%s%04d", prefix, urut+1)

	res, err := tx.ExecContext(ctx,
		"INSERT INTO retur (kode, penjualan_id, user_id, alasan, total_refund) VALUES (?, ?, ?, ?, ?)",
		kode, in.PenjualanID, in.UserID, in.Alasan, total)
	if err != nil {
		return 0, fmt.Errorf("simpan retur: %w", err)
	}
	returID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("id retur: %w", err)
	}

	for _, h := range hasil {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO retur_item (retur_id, penjualan_item_batch_id, nama_obat, qty_dasar, kondisi, kembali_ke_stok, nilai_refund)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			returID, h.item.PIBID, h.namaObat, h.item.Qty, h.item.Kondisi, h.restock, h.refund); err != nil {
			return 0, fmt.Errorf("simpan item retur: %w", err)
		}
		if h.restock {
			if _, err := tx.ExecContext(ctx,
				"UPDATE batch SET stok_dasar = stok_dasar + ? WHERE id = ?", h.item.Qty, h.batchID); err != nil {
				return 0, fmt.Errorf("kembalikan stok batch: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit retur: %w", err)
	}
	return returID, nil
}
