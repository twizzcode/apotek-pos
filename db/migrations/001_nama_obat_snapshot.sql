ALTER TABLE retur_item  ADD COLUMN nama_obat VARCHAR(120) NULL AFTER penjualan_item_batch_id;
ALTER TABLE opname_item ADD COLUMN nama_obat VARCHAR(120) NULL AFTER batch_id;

UPDATE retur_item ri
JOIN penjualan_item_batch pib ON pib.id = ri.penjualan_item_batch_id
JOIN penjualan_item pi ON pi.id = pib.penjualan_item_id
JOIN obat o ON o.id = pi.obat_id
SET ri.nama_obat = o.nama;

UPDATE opname_item oi
JOIN batch b ON b.id = oi.batch_id
JOIN obat o ON o.id = b.obat_id
SET oi.nama_obat = o.nama;

ALTER TABLE retur_item  MODIFY nama_obat VARCHAR(120) NOT NULL;
ALTER TABLE opname_item MODIFY nama_obat VARCHAR(120) NOT NULL;