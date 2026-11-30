// Run: node --test tests/penerimaan-satuan.test.js
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { test } = require('node:test');
const vm = require('node:vm');

test('satuan mengikuti obat per baris dan pilihan lama dibersihkan', () => {
  const listeners = {};
  const unit = { A: ['tablet', 'strip'], B: ['botol'] };
  vm.runInNewContext(fs.readFileSync('static/js/app.js', 'utf8'), {
    document: {
      addEventListener: (event, fn) => { listeners[event] = fn; },
      querySelector: () => null,
      getElementById: id => ({ content: { cloneNode: () => unit[id.at(-1)] } }),
    },
    Option: function (text, value) { this.value = value; },
  });
  function row() {
    const satuan = {
      replaceChildren(option) { this.values = [option.value]; this.value = option.value; },
      append(options) { this.values.push(...options); },
    };
    const obat = { matches: () => true, closest: () => ({ querySelector: () => satuan }) };
    return { satuan, pilih(value) { obat.value = value; listeners.change({ target: obat }); } };
  }
  const pertama = row();
  const kedua = row();
  pertama.pilih('A');
  kedua.pilih('B');
  assert.deepEqual(pertama.satuan.values, ['', 'tablet', 'strip']);
  assert.deepEqual(kedua.satuan.values, ['', 'botol']);
  pertama.satuan.value = 'strip';
  pertama.pilih('B');
  assert.deepEqual(pertama.satuan.values, ['', 'botol']);
  assert.equal(pertama.satuan.value, '');
  pertama.pilih('');
  assert.equal(pertama.satuan.disabled, true);
  assert.equal(kedua.satuan.disabled, false);
});
