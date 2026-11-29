package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twizzcode/apotek-pos/internal/model"
)

var penerimaanTestDriverID uint64

func TestKonversiBatchSatuanPenerimaanKeDasar(t *testing.T) {
	tests := []struct {
		name      string
		qty       int64
		hargaBeli int64
		isi       int64
		wantStok  int64
		wantHPP   string
	}{
		{name: "box berisi 100 tablet", qty: 10, hargaBeli: 65000, isi: 100, wantStok: 1000, wantHPP: "650.0000"},
		{name: "strip berisi 10 tablet", qty: 5, hargaBeli: 65000, isi: 10, wantStok: 50, wantHPP: "6500.0000"},
		{name: "HPP dibulatkan empat desimal", qty: 3, hargaBeli: 1, isi: 3, wantStok: 9, wantHPP: "0.3333"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stok, hpp, err := konversiBatch(test.qty, test.hargaBeli, test.isi)
			if err != nil {
				t.Fatalf("konversiBatch() error = %v", err)
			}
			if stok != test.wantStok || hpp != test.wantHPP {
				t.Fatalf("konversiBatch() = (%d, %s), ingin (%d, %s)", stok, hpp, test.wantStok, test.wantHPP)
			}
		})
	}
}

func TestKonversiBatchMenolakStokMelebihiBatasDatabase(t *testing.T) {
	if _, _, err := konversiBatch(4294967296, 1, 1); err == nil {
		t.Fatal("konversiBatch() harus menolak stok yang melebihi INT UNSIGNED")
	}
}

func TestBuatRollbackSemuaSaatBatchItemKeduaGagal(t *testing.T) {
	state := &penerimaanRollbackState{}
	driverName := fmt.Sprintf("penerimaan-rollback-%d", atomic.AddUint64(&penerimaanTestDriverID, 1))
	sql.Register(driverName, penerimaanRollbackDriver{state: state})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	tanggal := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	input := model.PenerimaanInput{
		NoFaktur: "INV-ROLLBACK", PBFID: 1, UserID: 2, Tanggal: tanggal, Total: 300,
		Items: []model.PenerimaanItemInput{
			{ObatID: 7, ObatSatuanID: 11, Qty: 1, HargaBeli: 100, Subtotal: 100, NoBatch: "B-1", ExpiredAt: tanggal.AddDate(1, 0, 0)},
			{ObatID: 7, ObatSatuanID: 11, Qty: 2, HargaBeli: 100, Subtotal: 200, NoBatch: "B-2", ExpiredAt: tanggal.AddDate(1, 0, 0)},
		},
	}
	if _, err := (&PenerimaanRepository{DB: db}).Buat(context.Background(), input); err == nil {
		t.Fatal("Buat() seharusnya gagal saat penyimpanan batch item kedua gagal")
	}

	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.rolledBack || state.committed {
		t.Fatalf("transaksi harus rollback tanpa commit: rolledBack=%t committed=%t", state.rolledBack, state.committed)
	}
	if state.attemptedHeaders != 1 || state.attemptedItems != 2 || state.attemptedBatches != 2 {
		t.Fatalf("langkah transaksi tidak sesuai skenario: header=%d item=%d batch=%d",
			state.attemptedHeaders, state.attemptedItems, state.attemptedBatches)
	}
	if state.persistedHeaders != 0 || state.persistedItems != 0 || state.persistedBatches != 0 {
		t.Fatalf("rollback meninggalkan data: header=%d item=%d batch=%d",
			state.persistedHeaders, state.persistedItems, state.persistedBatches)
	}
}

func TestBuatMenolakNomorFakturDuplikatSebelumInsert(t *testing.T) {
	state := &penerimaanRollbackState{invoiceExists: true}
	driverName := fmt.Sprintf("penerimaan-duplicate-%d", atomic.AddUint64(&penerimaanTestDriverID, 1))
	sql.Register(driverName, penerimaanRollbackDriver{state: state})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = (&PenerimaanRepository{DB: db}).Buat(context.Background(), model.PenerimaanInput{
		NoFaktur: "INV-DUPLIKAT", PBFID: 1,
	})
	if !errors.Is(err, model.ErrNoFakturDuplikat) {
		t.Fatalf("Buat() error = %v, ingin ErrNoFakturDuplikat", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.attemptedHeaders != 0 || !state.rolledBack || state.committed {
		t.Fatalf("nomor duplikat harus ditolak sebelum insert dan rollback: %+v", state)
	}
}

type penerimaanRollbackState struct {
	mu sync.Mutex

	attemptedHeaders int
	attemptedItems   int
	attemptedBatches int
	pendingHeaders   int
	pendingItems     int
	pendingBatches   int
	persistedHeaders int
	persistedItems   int
	persistedBatches int
	invoiceExists    bool
	rolledBack       bool
	committed        bool
}

type penerimaanRollbackDriver struct{ state *penerimaanRollbackState }

func (d penerimaanRollbackDriver) Open(string) (driver.Conn, error) {
	return penerimaanRollbackConn{state: d.state}, nil
}

type penerimaanRollbackConn struct{ state *penerimaanRollbackState }

func (c penerimaanRollbackConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not expected in this test")
}
func (c penerimaanRollbackConn) Close() error { return nil }
func (c penerimaanRollbackConn) Begin() (driver.Tx, error) {
	return penerimaanRollbackTx{state: c.state}, nil
}
func (c penerimaanRollbackConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return penerimaanRollbackTx{state: c.state}, nil
}
func (c penerimaanRollbackConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "FROM pbf"):
		return &penerimaanTestRows{columns: []string{"id"}, data: [][]driver.Value{{int64(1)}}}, nil
	case strings.Contains(query, "FROM penerimaan WHERE no_faktur"):
		if c.state.invoiceExists {
			return &penerimaanTestRows{columns: []string{"id"}, data: [][]driver.Value{{int64(44)}}}, nil
		}
		return &penerimaanTestRows{columns: []string{"id"}}, nil
	case strings.Contains(query, "FROM obat_satuan"):
		return &penerimaanTestRows{columns: []string{"obat_id", "isi"}, data: [][]driver.Value{{int64(7), int64(10)}}}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}
func (c penerimaanRollbackConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	normalized := strings.ToLower(strings.Join(strings.Fields(query), " "))
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	switch {
	case strings.HasPrefix(normalized, "insert into penerimaan ("):
		c.state.attemptedHeaders++
		c.state.pendingHeaders++
		return penerimaanTestResult{lastID: 100}, nil
	case strings.HasPrefix(normalized, "insert into penerimaan_item"):
		c.state.attemptedItems++
		c.state.pendingItems++
		return penerimaanTestResult{lastID: int64(200 + c.state.attemptedItems)}, nil
	case strings.HasPrefix(normalized, "insert into batch"):
		c.state.attemptedBatches++
		if c.state.attemptedBatches == 2 {
			return nil, errors.New("simulated database constraint failure")
		}
		c.state.pendingBatches++
		return penerimaanTestResult{lastID: int64(c.state.attemptedBatches)}, nil
	default:
		return nil, fmt.Errorf("unexpected execution: %s", query)
	}
}

type penerimaanTestResult struct{ lastID int64 }

func (r penerimaanTestResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (penerimaanTestResult) RowsAffected() (int64, error)   { return 1, nil }

type penerimaanRollbackTx struct{ state *penerimaanRollbackState }

func (tx penerimaanRollbackTx) Commit() error {
	tx.state.mu.Lock()
	defer tx.state.mu.Unlock()
	tx.state.committed = true
	tx.state.persistedHeaders = tx.state.pendingHeaders
	tx.state.persistedItems = tx.state.pendingItems
	tx.state.persistedBatches = tx.state.pendingBatches
	return nil
}
func (tx penerimaanRollbackTx) Rollback() error {
	tx.state.mu.Lock()
	defer tx.state.mu.Unlock()
	tx.state.rolledBack = true
	tx.state.pendingHeaders = 0
	tx.state.pendingItems = 0
	tx.state.pendingBatches = 0
	return nil
}

type penerimaanTestRows struct {
	columns []string
	data    [][]driver.Value
	index   int
}

func (r *penerimaanTestRows) Columns() []string { return r.columns }
func (r *penerimaanTestRows) Close() error      { return nil }
func (r *penerimaanTestRows) Next(dest []driver.Value) error {
	if r.index >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.index])
	r.index++
	return nil
}

var (
	_ driver.Driver         = penerimaanRollbackDriver{}
	_ driver.Conn           = penerimaanRollbackConn{}
	_ driver.ConnBeginTx    = penerimaanRollbackConn{}
	_ driver.QueryerContext = penerimaanRollbackConn{}
	_ driver.ExecerContext  = penerimaanRollbackConn{}
	_ driver.Tx             = penerimaanRollbackTx{}
	_ driver.Rows           = (*penerimaanTestRows)(nil)
)
