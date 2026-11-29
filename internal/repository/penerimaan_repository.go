package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/twizzcode/apotek-pos/internal/model"
)

type PenerimaanRepository struct{ DB *sql.DB }

func (r *PenerimaanRepository) Daftar(ctx context.Context, filter model.PenerimaanFilter) ([]model.Penerimaan, error) {
	query := `SELECT p.id, p.no_faktur, p.tanggal, p.pbf_id, b.nama, p.user_id, u.nama,
			p.total, p.created_at, COUNT(i.id)
		FROM penerimaan p
		JOIN pbf b ON b.id = p.pbf_id
		JOIN users u ON u.id = p.user_id
		LEFT JOIN penerimaan_item i ON i.penerimaan_id = p.id
		WHERE 1 = 1`
	args := make([]any, 0, 4)
	if filter.Dari != nil {
		query += " AND p.tanggal >= ?"
		args = append(args, *filter.Dari)
	}
	if filter.Sampai != nil {
		query += " AND p.tanggal <= ?"
		args = append(args, *filter.Sampai)
	}
	if filter.Query != "" {
		query += " AND (p.no_faktur LIKE ? OR b.nama LIKE ?)"
		args = append(args, "%"+filter.Query+"%", "%"+filter.Query+"%")
	}
	query += ` GROUP BY p.id, p.no_faktur, p.tanggal, p.pbf_id, b.nama,
		p.user_id, u.nama, p.total, p.created_at
		ORDER BY p.tanggal DESC, p.id DESC`

	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar penerimaan: %w", err)
	}
	defer rows.Close()

	daftar := make([]model.Penerimaan, 0)
	for rows.Next() {
		var penerimaan model.Penerimaan
		if err := rows.Scan(
			&penerimaan.ID, &penerimaan.NoFaktur, &penerimaan.Tanggal,
			&penerimaan.PBFID, &penerimaan.PBF, &penerimaan.UserID,
			&penerimaan.Petugas, &penerimaan.Total, &penerimaan.CreatedAt,
			&penerimaan.JumlahItem,
		); err != nil {
			return nil, fmt.Errorf("scan daftar penerimaan: %w", err)
		}
		daftar = append(daftar, penerimaan)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca daftar penerimaan: %w", err)
	}
	return daftar, nil
}

func (r *PenerimaanRepository) ByID(ctx context.Context, id int64) (model.Penerimaan, error) {
	var penerimaan model.Penerimaan
	err := r.DB.QueryRowContext(ctx, `SELECT p.id, p.no_faktur, p.pbf_id, b.nama,
			p.tanggal, p.user_id, u.nama, p.total, p.created_at
		FROM penerimaan p
		JOIN pbf b ON b.id = p.pbf_id
		JOIN users u ON u.id = p.user_id
		WHERE p.id = ?`, id).Scan(
		&penerimaan.ID, &penerimaan.NoFaktur, &penerimaan.PBFID, &penerimaan.PBF,
		&penerimaan.Tanggal, &penerimaan.UserID, &penerimaan.Petugas,
		&penerimaan.Total, &penerimaan.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return penerimaan, model.ErrNotFound
	}
	if err != nil {
		return penerimaan, fmt.Errorf("cari penerimaan: %w", err)
	}

	rows, err := r.DB.QueryContext(ctx, `SELECT i.id, os.obat_id, o.nama, i.obat_satuan_id,
			os.satuan_id, s.nama, os.isi, sd.nama, i.qty, i.harga_beli, i.subtotal,
			b.no_batch, b.expired_at, b.stok_awal_dasar, b.harga_beli_dasar
		FROM penerimaan_item i
		JOIN obat_satuan os ON os.id = i.obat_satuan_id
		JOIN obat o ON o.id = os.obat_id
		JOIN satuan s ON s.id = os.satuan_id
		JOIN satuan sd ON sd.id = o.satuan_dasar_id
		JOIN batch b ON b.penerimaan_item_id = i.id
		WHERE i.penerimaan_id = ?
		ORDER BY i.id`, id)
	if err != nil {
		return penerimaan, fmt.Errorf("daftar item penerimaan: %w", err)
	}
	defer rows.Close()

	penerimaan.Items = make([]model.PenerimaanItem, 0)
	for rows.Next() {
		var item model.PenerimaanItem
		if err := rows.Scan(
			&item.ID, &item.ObatID, &item.NamaObat, &item.ObatSatuanID,
			&item.SatuanID, &item.NamaSatuan, &item.Isi, &item.SatuanDasar, &item.Qty,
			&item.HargaBeli, &item.Subtotal, &item.NoBatch, &item.ExpiredAt,
			&item.StokAwalDasar, &item.HargaBeliDasar,
		); err != nil {
			return penerimaan, fmt.Errorf("scan item penerimaan: %w", err)
		}
		penerimaan.Items = append(penerimaan.Items, item)
	}
	if err := rows.Err(); err != nil {
		return penerimaan, fmt.Errorf("baca item penerimaan: %w", err)
	}
	penerimaan.JumlahItem = len(penerimaan.Items)
	return penerimaan, nil
}

func (r *PenerimaanRepository) Buat(ctx context.Context, input model.PenerimaanInput) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mulai transaksi penerimaan: %w", err)
	}
	defer tx.Rollback()

	var pbfID int64
	err = tx.QueryRowContext(ctx,
		"SELECT id FROM pbf WHERE id = ? AND aktif = TRUE FOR UPDATE",
		input.PBFID,
	).Scan(&pbfID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrPBFNonaktif
	}
	if err != nil {
		return 0, fmt.Errorf("periksa PBF penerimaan: %w", err)
	}

	var penerimaanExists int64
	err = tx.QueryRowContext(ctx,
		"SELECT id FROM penerimaan WHERE no_faktur = ? FOR UPDATE",
		input.NoFaktur,
	).Scan(&penerimaanExists)
	if err == nil {
		return 0, model.ErrNoFakturDuplikat
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("periksa nomor faktur: %w", err)
	}

	result, err := tx.ExecContext(ctx,
		"INSERT INTO penerimaan (no_faktur, pbf_id, tanggal, user_id, total) VALUES (?, ?, ?, ?, ?)",
		input.NoFaktur, input.PBFID, input.Tanggal, input.UserID, input.Total)
	if err != nil {
		return 0, fmt.Errorf("simpan penerimaan: %w", err)
	}
	penerimaanID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("ambil ID penerimaan: %w", err)
	}

	for i, item := range input.Items {
		var obatID, isi int64
		err := tx.QueryRowContext(ctx, `SELECT os.obat_id, os.isi
			FROM obat_satuan os
			JOIN obat o ON o.id = os.obat_id
			WHERE os.id = ? AND o.aktif = TRUE AND o.deleted_at IS NULL
			FOR UPDATE`, item.ObatSatuanID).Scan(&obatID, &isi)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("item %d: %w", i+1, model.ErrObatSatuanInvalid)
		}
		if err != nil {
			return 0, fmt.Errorf("periksa satuan item %d: %w", i+1, err)
		}
		if obatID != item.ObatID {
			return 0, fmt.Errorf("item %d: %w", i+1, model.ErrObatSatuanMismatch)
		}

		stokDasar, hppDasar, err := konversiBatch(item.Qty, item.HargaBeli, isi)
		if err != nil {
			return 0, fmt.Errorf("item %d: %w: %v", i+1, model.ErrKonversiPenerimaan, err)
		}
		itemResult, err := tx.ExecContext(ctx, `INSERT INTO penerimaan_item
			(penerimaan_id, obat_satuan_id, qty, harga_beli, subtotal)
			VALUES (?, ?, ?, ?, ?)`,
			penerimaanID, item.ObatSatuanID, item.Qty, item.HargaBeli, item.Subtotal)
		if err != nil {
			return 0, fmt.Errorf("simpan item penerimaan %d: %w", i+1, err)
		}
		itemID, err := itemResult.LastInsertId()
		if err != nil {
			return 0, fmt.Errorf("ambil ID item penerimaan %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO batch
			(penerimaan_item_id, obat_id, no_batch, expired_at, harga_beli_dasar, stok_dasar, stok_awal_dasar)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			itemID, obatID, item.NoBatch, item.ExpiredAt, hppDasar, stokDasar, stokDasar); err != nil {
			return 0, fmt.Errorf("simpan batch item %d: %w", i+1, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit penerimaan: %w", err)
	}
	return penerimaanID, nil
}

func konversiBatch(qty, hargaBeli, isi int64) (int64, string, error) {
	if qty <= 0 || hargaBeli < 0 || isi <= 0 {
		return 0, "", fmt.Errorf("qty, harga beli, atau isi satuan tidak valid")
	}
	if qty > math.MaxUint32/isi {
		return 0, "", fmt.Errorf("stok dasar melebihi batas database")
	}
	stokDasar := qty * isi

	numerator := new(big.Int).Mul(big.NewInt(hargaBeli), big.NewInt(10000))
	numerator.Add(numerator, new(big.Int).Div(big.NewInt(isi), big.NewInt(2)))
	scaled := numerator.Div(numerator, big.NewInt(isi))
	if scaled.Cmp(big.NewInt(999999999999999)) > 0 {
		return 0, "", fmt.Errorf("harga beli dasar melebihi batas database")
	}
	whole, fraction := new(big.Int), new(big.Int)
	whole.QuoRem(scaled, big.NewInt(10000), fraction)
	return stokDasar, fmt.Sprintf("%s.%04d", whole.String(), fraction.Int64()), nil
}
