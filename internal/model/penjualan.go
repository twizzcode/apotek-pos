package model

// ItemKeranjang adalah input dari kasir.
type ItemKeranjang struct {
	ObatID       int64
	ObatSatuanID int64
	Qty          int64
}

// BarisKeranjang adalah item yang sudah dihitung server.
type BarisKeranjang struct {
	ItemKeranjang
	Nama     string
	Satuan   string
	QtyDasar int64
	Harga    int64
	Subtotal int64
}

type Keranjang struct {
	Baris []BarisKeranjang
	Total int64
}
