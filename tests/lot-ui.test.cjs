const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function page() {
  const fields = new Map();
  const $ = id => {
    if (!fields.has(id)) fields.set(id, {value: '', options: [{}, {}], textContent: '', disabled: false});
    return fields.get(id);
  };
  const context = vm.createContext({$, fmt: String, esc: value => String(value).replaceAll('<', '&lt;').replaceAll('"', '&quot;')});
  vm.runInContext(fs.readFileSync('web/js/transactions.js', 'utf8'), context);
  vm.runInContext(`
    countProducts = [{id:'p',sku:'SKU',name:'Product',unit:'PCS'}];
    countLocations = [{id:'l',code:'A'}];
    countInventory = [{product_id:'p',location_id:'l',qty:12}];
    countLots = [{product_id:'p',location_id:'l',lot_no:'L1',qty:5}, {product_id:'p',location_id:'l',lot_no:'EMPTY',qty:0}];
  `, context);
  $('cMode').value = 'inventory'; $('cLoc').value = 'A'; $('cSku').value = 'SKU';
  return {context, $};
}

test('count preview uses the selected lot balance including zero', () => {
  const {context, $} = page();
  assert.equal(vm.runInContext('countSelection().qty', context), 12);
  $('cLot').value = 'L1';
  assert.equal(vm.runInContext('countSelection().qty', context), 5);
  $('cQty').value = '3'; vm.runInContext('updateCountPreview()', context);
  assert.match($('countDifference').textContent, /-2/);
  $('cLot').value = 'EMPTY';
  assert.equal(vm.runInContext('countSelection().qty', context), 0);
});

test('lot options include empty lots and reset the count input', () => {
  const {context, $} = page();
  $('cQty').value = '99';
  vm.runInContext('renderCountLots()', context);
  assert.match($('cLot').innerHTML, /L1/);
  assert.match($('cLot').innerHTML, /EMPTY/);
  assert.equal($('cQty').value, '');
});

test('manual adjustment sends the chosen lot', async () => {
  const {context, $} = page();
  let body;
  context.postAction = async (url, value) => { assert.equal(url, '/api/adjustments'); body = value; };
  context.showAdjustmentHistory = async () => {};
  context.alert = error => { throw new Error(error); };
  $('aSku').value = 'SKU'; $('aLoc').value = 'A'; $('aLot').value = ' L1 ';
  $('aQty').value = '2'; $('aDirection').value = 'OUT';
  await vm.runInContext('submitAdjustment()', context);
  assert.equal(body.lot_no, 'L1'); assert.equal(body.qty, 2);
  assert.equal($('adjustmentSubmit').disabled, false);
});
