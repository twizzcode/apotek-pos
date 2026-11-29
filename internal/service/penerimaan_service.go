package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/twizzcode/apotek-pos/internal/model"
)

type penerimaanRepository interface {
	Daftar(context.Context, model.PenerimaanFilter) ([]model.Penerimaan, error)
	ByID(context.Context, int64) (model.Penerimaan, error)
	Buat(context.Context, model.PenerimaanInput) (int64, error)
}

type PenerimaanService struct{ Repo penerimaanRepository }

const penerimaanDateLayout = "2006-01-02"

func (s *PenerimaanService) Daftar(ctx context.Context, dari, sampai, query string) ([]model.Penerimaan, error) {
	filter := model.PenerimaanFilter{Query: strings.TrimSpace(query)}
	if value := strings.TrimSpace(dari); value != "" {
		tanggal, err := time.ParseInLocation(penerimaanDateLayout, value, time.Local)
		if err != nil {
			return nil, &ValidasiError{"Tanggal mulai tidak valid"}
		}
		filter.Dari = &tanggal
	}
	if value := strings.TrimSpace(sampai); value != "" {
		tanggal, err := time.ParseInLocation(penerimaanDateLayout, value, time.Local)
		if err != nil {
			return nil, &ValidasiError{"Tanggal akhir tidak valid"}
		}
		filter.Sampai = &tanggal
	}
	if filter.Dari != nil && filter.Sampai != nil && filter.Dari.After(*filter.Sampai) {
		return nil, &ValidasiError{"Tanggal mulai tidak boleh setelah tanggal akhir"}
	}
	return s.Repo.Daftar(ctx, filter)
}

func (s *PenerimaanService) ByID(ctx context.Context, id int64) (model.Penerimaan, error) {
	if id <= 0 {
		return model.Penerimaan{}, &ValidasiError{"ID penerimaan tidak valid"}
	}
	return s.Repo.ByID(ctx, id)
}

func (s *PenerimaanService) Buat(ctx context.Context, input model.PenerimaanInput) (int64, error) {
	input.NoFaktur = strings.TrimSpace(input.NoFaktur)
	if input.NoFaktur == "" || utf8.RuneCountInString(input.NoFaktur) > 60 {
		return 0, &ValidasiError{"Nomor faktur wajib diisi (maksimal 60 karakter)"}
	}
	if input.PBFID <= 0 {
		return 0, &ValidasiError{"PBF wajib dipilih"}
	}
	if input.UserID <= 0 {
		return 0, &ValidasiError{"Pengguna tidak valid"}
	}
	if input.Tanggal.IsZero() {
		return 0, &ValidasiError{"Tanggal faktur wajib diisi"}
	}
	input.Tanggal = time.Date(input.Tanggal.Year(), input.Tanggal.Month(), input.Tanggal.Day(), 0, 0, 0, 0, input.Tanggal.Location())
	if len(input.Items) == 0 {
		return 0, &ValidasiError{"Tambahkan minimal satu item penerimaan"}
	}

	var total int64
	for i := range input.Items {
		item := &input.Items[i]
		if item.ObatID <= 0 || item.ObatSatuanID <= 0 {
			return 0, &ValidasiError{itemError(i, "obat dan satuan wajib dipilih")}
		}
		if item.Qty <= 0 || item.Qty > math.MaxUint32 {
			return 0, &ValidasiError{itemError(i, "qty harus lebih dari 0")}
		}
		if item.HargaBeli < 0 {
			return 0, &ValidasiError{itemError(i, "harga beli tidak boleh negatif")}
		}
		if item.NoBatch = strings.TrimSpace(item.NoBatch); item.NoBatch == "" || utf8.RuneCountInString(item.NoBatch) > 80 {
			return 0, &ValidasiError{itemError(i, "nomor batch wajib diisi (maksimal 80 karakter)")}
		}
		if item.ExpiredAt.IsZero() {
			return 0, &ValidasiError{itemError(i, "tanggal kedaluwarsa wajib diisi")}
		}
		item.ExpiredAt = time.Date(item.ExpiredAt.Year(), item.ExpiredAt.Month(), item.ExpiredAt.Day(), 0, 0, 0, 0, item.ExpiredAt.Location())
		if !item.ExpiredAt.After(input.Tanggal) {
			return 0, &ValidasiError{itemError(i, "tanggal kedaluwarsa harus setelah tanggal penerimaan")}
		}
		if item.HargaBeli != 0 && item.Qty > math.MaxInt64/item.HargaBeli {
			return 0, &ValidasiError{itemError(i, "subtotal melebihi batas")}
		}
		item.Subtotal = item.Qty * item.HargaBeli
		if total > math.MaxInt64-item.Subtotal {
			return 0, &ValidasiError{"Total penerimaan melebihi batas"}
		}
		total += item.Subtotal
	}
	input.Total = total

	id, err := s.Repo.Buat(ctx, input)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return 0, &ValidasiError{"Nomor faktur atau nomor batch sudah digunakan"}
		}
		switch {
		case errors.Is(err, model.ErrNoFakturDuplikat):
			return 0, &ValidasiError{model.ErrNoFakturDuplikat.Error()}
		case errors.Is(err, model.ErrPBFNonaktif):
			return 0, &ValidasiError{"PBF tidak ditemukan atau nonaktif"}
		case errors.Is(err, model.ErrObatSatuanInvalid):
			return 0, &ValidasiError{err.Error()}
		case errors.Is(err, model.ErrObatSatuanMismatch):
			return 0, &ValidasiError{err.Error()}
		case errors.Is(err, model.ErrKonversiPenerimaan):
			return 0, &ValidasiError{err.Error()}
		}
		return 0, err
	}
	return id, nil
}

func itemError(index int, message string) string {
	return fmt.Sprintf("Item %d: %s", index+1, message)
}
