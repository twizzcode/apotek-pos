const rupiah = value => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(value);

function isiSatuanPenerimaan(obat) {
  const satuan = obat.closest(".receipt-row").querySelector('[name="obat_satuan_id"]');
  const pilihan = obat.value && document.getElementById(`receipt-units-${obat.value}`);
  satuan.replaceChildren(new Option(pilihan ? "Pilih satuan" : "Pilih obat dulu", ""));
  if (pilihan) satuan.append(pilihan.content.cloneNode(true));
  satuan.disabled = !pilihan;
}

document.addEventListener("change", event => {
  if (event.target.matches('.receipt-row [name="obat_id"]')) isiSatuanPenerimaan(event.target);
});

document.addEventListener("click", event => {
  const remove = event.target.closest(".row-remove");
  if (remove && remove.closest("[data-list]").children.length > 1) remove.closest(".repeat-row").remove();
  const add = event.target.closest("[data-add-row]");
  if (add) {
    const list = document.querySelector(`[data-list="${add.dataset.addRow}"]`);
    const row = list.firstElementChild.cloneNode(true);
    const savedUnit = row.querySelector("[data-saved-unit]");
    if (savedUnit) {
      savedUnit.remove();
      row.querySelector('select[name="satuan_id"]').disabled = false;
      row.querySelector(".row-remove").hidden = false;
    }
    row.querySelectorAll("input").forEach(input => input.value = input.type === "number" ? "1" : "");
    if (row.matches(".receipt-row")) {
      const obat = row.querySelector('[name="obat_id"]');
      obat.value = "";
      isiSatuanPenerimaan(obat);
    }
    list.append(row);
  }

  if (event.target.closest("[data-print]")) window.print();
});

const cartList = document.querySelector("[data-cart-list]");
const kunci = "keranjang-kasir";
let cart = [];
let total = 0;
let antrean = Promise.resolve();

const aman = teks => String(teks).replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`);

// Setiap perubahan dicek server dulu. Kalau ditolak, keranjang lama dipakai.
function ubahKeranjang(buat, saatDitolak) {
  antrean = antrean.then(async () => {
    const items = buat(cart.map(({ ObatID, ObatSatuanID, Qty }) => ({ ObatID, ObatSatuanID, Qty })));
    const res = await fetch("/kasir/hitung", { method: "POST", body: JSON.stringify(items) });
    if (!res.ok) {
      alert(await res.text());
      if (res.status === 400) saatDitolak?.();
      return;
    }
    const data = await res.json();
    cart = data.Baris || [];
    total = data.Total;
    sessionStorage.setItem(kunci, JSON.stringify(cart));
    renderCart();
  }).catch(() => alert("Keranjang gagal diperbarui. Muat ulang halaman."));
}

function renderCart() {
  cartList.innerHTML = cart.length ? cart.map((item, i) => `<div class="cart-item"><div><strong>${aman(item.Nama)}</strong><small>${aman(item.Satuan)} · ${rupiah(item.Harga)}</small></div><div class="qty"><button type="button" data-cart-minus="${i}">−</button><span>${item.Qty}</span><button type="button" data-cart-plus="${i}">+</button></div><b>${rupiah(item.Subtotal)}</b></div>`).join("") : '<div class="cart-empty">Pilih obat untuk menambahkannya.</div>';
  document.querySelector("[data-cart-total]").textContent = rupiah(total);
  updateChange();
}

function updateChange() {
  const payment = Number(document.querySelector("[data-payment]")?.value || 0);
  const change = document.querySelector("[data-change]");
  if (change) change.textContent = rupiah(Math.max(0, payment - total));
}

document.addEventListener("click", event => {
  const product = event.target.closest("[data-obat-id]");
  const plus = event.target.closest("[data-cart-plus]");
  const minus = event.target.closest("[data-cart-minus]");

  if (product) {
    const ObatID = Number(product.dataset.obatId);
    const ObatSatuanID = Number(product.dataset.obatSatuanId);
    ubahKeranjang(items => {
      const ada = items.find(i => i.ObatSatuanID === ObatSatuanID);
      ada ? ada.Qty++ : items.push({ ObatID, ObatSatuanID, Qty: 1 });
      return items;
    });
  }
  if (plus || minus) {
    const index = Number(plus ? plus.dataset.cartPlus : minus.dataset.cartMinus);
    const id = cart[index].ObatSatuanID;
    ubahKeranjang(items => items
      .map(i => i.ObatSatuanID === id ? { ...i, Qty: i.Qty + (plus ? 1 : -1) } : i)
      .filter(i => i.Qty > 0));
  }
  if (event.target.closest("[data-clear-cart]")) ubahKeranjang(() => []);
});

document.querySelector("[data-payment]")?.addEventListener("input", updateChange);

document.querySelector("[data-checkout]")?.addEventListener("click", async event => {
  const tombol = event.currentTarget;
  tombol.disabled = true;
  try {
    await antrean;
    const Bayar = Number(document.querySelector("[data-payment]").value);
    const res = await fetch("/kasir/bayar", { method: "POST", body: JSON.stringify({ Items: cart, Bayar }) });
    if (!res.ok) return alert(await res.text());
    sessionStorage.removeItem(kunci);
    alert("Transaksi berhasil");
    location.reload();
  } catch {
    alert("Koneksi gagal. Cek riwayat transaksi sebelum mencoba lagi.");
  } finally {
    tombol.disabled = false;
  }
});

// Pulihkan keranjang setelah cari obat atau refresh.
if (cartList) {
  cart = JSON.parse(sessionStorage.getItem(kunci) || "[]");
  ubahKeranjang(items => items, () => ubahKeranjang(() => []));
}

document.addEventListener("input", event => {
  if (!event.target.matches(".opname-count")) return;
  const diff = Number(event.target.value) - Number(event.target.dataset.system);
  const cell = event.target.closest("tr").querySelector(".stock-diff");
  cell.textContent = diff > 0 ? `+${diff}` : String(diff).replace("-", "−");
  cell.className = `stock-diff ${diff > 0 ? "text-success" : diff < 0 ? "text-danger" : ""}`;
  const reason = event.target.closest("tr").querySelector("td:last-child input");
  reason.disabled = diff === 0;
  if (!diff) reason.value = "";
});
