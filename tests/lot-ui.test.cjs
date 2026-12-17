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
  const context = vm.createContext({$, confirm:()=>true, quantityEditor:(_,i,n)=>String(n), badge:String, fmt: String, esc: value => String(value).replaceAll('<', '&lt;').replaceAll('"', '&quot;')});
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

test('product search matches partial names, SKU and barcode without case sensitivity', () => {
  const {context} = page();
  context.products = [
    {sku:'ABC-123', name:'นมสด', barcode:'980012'},
    {sku:'DEF-456', name:'Orange Juice'}
  ];
  const search = query => context.matchProducts(context.products, query).map(p => p.sku);
  assert.deepEqual(search('  bc-1 '), ['ABC-123']);
  assert.deepEqual(search('มส'), ['ABC-123']);
  assert.deepEqual(search('JUIC'), ['DEF-456']);
  assert.deepEqual(search('800'), ['ABC-123']);
  assert.deepEqual(search('missing'), []);
  assert.deepEqual(search(''), ['ABC-123', 'DEF-456']);
});

for (const pageName of ['issue', 'transfer']) {
  test(pageName + ' history opens a full document and returns to the selected row', () => {
    const {context, $} = page();
    vm.runInContext(fs.readFileSync('web/js/commercial.js', 'utf8'), context);
    context.dateFmt = context.dateSearchValue = String;
    context.table = (_, rows) => rows;
    context.renderSearchTable = (_, rows) => assert.equal(rows.length, 1);
    context.documentBody = lines => lines.map(x => x.product.sku).join(',');
    context.documentActions = id => assert.equal(id, pageName + 'DocActions');
    const history = $(pageName+'History'), detail = $(pageName+'Detail');
    for (const el of [history,detail]) {
      el.classList = {add: () => el.hidden = true, remove: () => el.hidden = false};
    }
    const back = $(pageName+'DetailBack');
    let focus;
    back.focus = () => focus = back;
    const button = {dataset:{doc:'0'}, focus: () => focus = button};
    const rows = ['P1','P2'].map(sku => ({document_id:'doc1',product:{sku}}));
    context.renderMovementDocuments(pageName+'Table', rows, 1, 5, () => {}, 'Document', () => {});
    $(pageName+'Table').onclick({target:{closest: () => button}});
    assert.equal($(pageName+'DetailBody').innerHTML, 'P1,P2');
    assert.ok(history.hidden && !detail.hidden && focus === back);
    back.onclick();
    assert.ok(!history.hidden && detail.hidden && focus === button);
  });
}

test('transfer and adjustment reject non-integer quantities before adding a line', () => {
  const {context, $} = page();
  $('tFrom').value = $('aLoc').value = 'A';
  $('tTo').value = 'B';
  $('tSku').value = $('aSku').value = 'P1';
  for (const qty of ['0.3','1.25','0','-1','9007199254740992']) {
    $('tQty').value = $('aQty').value = qty;
    assert.throws(() => context.readTransferItem(), /จำนวนเต็ม/);
    assert.throws(() => context.readAdjustmentItem(), /จำนวนเต็ม/);
  }
});

test('adjustment submits staged and current products together with shared reference', async () => {
  const {context, $} = page();
  context.table = (_, rows) => rows.join('');
  context.badge = String;
  $('aSku').focus = () => {};
  $('aRef').value = 'ADJ-1';
  $('aSku').value = 'P1';
  $('aLoc').value = 'A';
  $('aQty').value = '3';
  $('aDirection').value = 'IN';
  context.addAdjustmentItem();
  $('aSku').value = 'P2';
  $('aLoc').value = 'B';
  $('aQty').value = '2';
  $('aLot').value = 'L1';
  $('aDirection').value = 'OUT';
  const calls = [];
  context.postAction = (url, body) => {
    calls.push([url, JSON.parse(JSON.stringify(body))]);
    return {reference:body.reference};
  };
  context.showAdjustmentHistory = () => {};
  await context.submitAdjustment();
  assert.deepEqual(calls, [['/api/adjustments', {reference:'ADJ-1', reason_code:'', note:'', items:[
    {sku:'P1', location_code:'A', lot_no:'', direction:'IN', qty:3},
    {sku:'P2', location_code:'B', lot_no:'L1', direction:'OUT', qty:2}
  ]}]]);
});

test('transfer keeps locations and submits multiple products in one document', async () => {
  const {context, $} = page();
  context.table = (_, rows) => rows.join('');
  $('tSku').focus = () => {};
  vm.runInContext(`transferInventory = [
    {location:{code:'A'},product:{sku:'P1',name:'First'}},
    {location:{code:'A'},product:{sku:'P2',barcode:'002',name:'Second'}}
  ]`, context);
  $('tFrom').value = 'A';
  $('tTo').value = 'B';
  for (const sku of ['P1','002']) {
    $('tSku').value = sku;
    $('tQty').value = '2';
    context.addTransferItem();
    assert.equal($('tSku').value, '');
    assert.equal($('tFrom').value, 'A');
    assert.equal($('tTo').value, 'B');
  }
  assert.match($('transferItems').innerHTML, /First.*Second/s);
  const calls = [];
  context.postAction = (url, body) => {
    calls.push([url, JSON.parse(JSON.stringify(body.items))]);
    return {reference:'TRF-1'};
  };
  context.showTransferHistory = context.loadLocations = () => {};
  await context.submitTransfer();
  assert.deepEqual(calls, [['/api/transfer', ['P1','P2'].map(sku =>
    ({sku, from_location:'A', to_location:'B', qty:2}))]]);
});

test('transfer search only includes products at the selected source and deduplicates SKUs', () => {
  const {context, $} = page();
  vm.runInContext(`transferInventory = [
    {location:{code:'A'}, product:{sku:'P1'}},
    {location:{code:'B'}, product:{sku:'P1'}},
    {location:{code:'B'}, product:{sku:'P2'}}
  ]`, context);
  assert.equal(context.transferProducts().length, 2);
  $('tFrom').value = 'A';
  assert.equal(context.transferProducts().length, 1);
  assert.equal(context.transferProducts()[0].sku, 'P1');
});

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
  context.postAction = async (url, value) => { assert.equal(url, '/api/adjustments'); body = value; return {reference:'ADJ-2'}; };
  context.showAdjustmentHistory = async () => {};
  context.alert = error => { throw new Error(error); };
  $('aSku').value = 'SKU'; $('aLoc').value = 'A'; $('aLot').value = ' L1 ';
  $('aQty').value = '2'; $('aDirection').value = 'OUT';
  await vm.runInContext('submitAdjustment()', context);
  assert.equal(body.items.length, 1);
  assert.equal(body.items[0].lot_no, 'L1'); assert.equal(body.items[0].qty, 2);
  assert.equal($('adjustmentSubmit').disabled, false);
});
