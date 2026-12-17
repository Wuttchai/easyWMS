async function postAction(url,body,msgId) {
  const m=$(msgId);
  try {
    // Drafts saved by older versions can contain fractional quantities.
    const count=url==='/api/stock-count';
    for (const [index,item] of (body.items||[]).entries()) {
      const qty=count?item.counted_qty:item.qty;
      if (!Number.isSafeInteger(qty) || qty<(count?0:1)) {
        throw new Error(`รายการที่ ${index+1} ต้องเป็นจำนวนเต็มตั้งแต่ ${count?0:1} ขึ้นไป`);
      }
    }
    const active=typeof currentDocument!=='undefined'&&currentDocument;
    const headers={};
    if(active && '/api/'+forms[active.kind].url===url){
      if(active.saving||active.restoreFailed)throw Error('กรุณาตรวจสอบสถานะร่างก่อนบันทึก');
      if(active.row){
        headers['X-Draft-ID']=active.row.id;
        headers['X-Draft-Revision']=String(active.row.revision);
      }
    }
    const d=await api(url,{method:'POST',body:JSON.stringify(body),headers});
    finishDocument(url);
    m.className='msg success';
    m.textContent=(d.message||'บันทึกแล้ว')+' ✓';
    loadDashboard();
    return d;
  } catch(e) {
    m.className='msg error';
    m.textContent=e.message;
    throw e;
  }
}
const transferItemFields = ['tSku','tQty'];
let transferItems = [];
let editingLine = null;
function storeLine(rows,line) {
  const pos=rows.indexOf(editingLine);
  if (pos<0) rows.push(line);
  else {
    rows[pos]=line;
    endEdit(currentDocument.kind);
  }
}

function readTransferItem() {
  const item = {
    sku: $('tSku').value.trim(),
    from_location: $('tFrom').value,
    to_location: $('tTo').value,
    qty: Number($('tQty').value)
  };
  if (!item.sku || !item.from_location || !item.to_location || !Number.isSafeInteger(item.qty) || item.qty <= 0) {
    throw new Error('ระบุสินค้า ต้นทาง ปลายทาง และจำนวนเต็มตั้งแต่ 1 ขึ้นไป');
  }
  if (item.from_location === item.to_location) throw new Error('ต้นทางและปลายทางต้องต่างกัน');
  const product = exactProduct(transferProducts(), item.sku);
  if (!product) throw new Error('เลือกสินค้าที่มีสต๊อกในต้นทาง');
  item.sku = product.sku;
  if ($('tLot').value) item.lot_no = $('tLot').value;
  return item;
}

function renderTransferItems() {
  const names = new Map(transferInventory.map(row => [row.product?.sku, row.product?.name]));
  $('transferItems').innerHTML = transferItems.length ? `<h4>สินค้าในใบย้าย (${transferItems.length} รายการ)</h4>` + table(
    ['SKU','ชื่อสินค้า','ต้นทาง','ปลายทาง','Lot','จำนวน','จัดการ'],
    transferItems.map((item, index) => `<tr><td>${esc(item.sku)}</td><td>${esc(names.get(item.sku) || '-')}</td><td>${esc(item.from_location)}</td>
      <td>${esc(item.to_location)}</td><td>${esc(item.lot_no||"อัตโนมัติ")}</td><td>${quantityEditor("transfer",index,item.qty)}</td>
      <td><button class="mini" onclick="editLine('transfer',${index})">แก้ไข</button> <button class="ghost" onclick="removeTransferItem(${index})">ลบ</button></td></tr>`)
  ) : '';
}

function transferError(error) {
  $('transferMsg').className = 'msg error';
  $('transferMsg').textContent = error.message;
}

function addTransferItem() {
  try {
    storeLine(transferItems,readTransferItem());
    transferItemFields.forEach(id => $(id).value = '');
    transferSkuAuto = false;
    updateTransferSources();
    renderTransferItems();
    $('transferMsg').textContent = '';
    $('tSku').focus();
  } catch (error) {
    transferError(error);
  }
}

function removeTransferItem(index) {
  transferItems.splice(index, 1);
  renderTransferItems();
  const buttons = $('transferItems').querySelectorAll('button');
  (buttons[Math.min(index, buttons.length - 1)] || $('tFrom')).focus();
}

async function submitTransfer() {
  if ($('transferSubmit').disabled) return;
  try {
    const items = [...transferItems];
    if (!items.length || transferItemFields.some(id => $(id).value.trim())) items.push(readTransferItem());
    if (!confirm('ยืนยันย้ายสินค้า '+items.length+' รายการ และปรับสต็อกทันที?')) return;
    $('transferSubmit').disabled = true;
    $('transferFields').inert = true;
    const result = await postAction('/api/transfer', {
      items, reference: $('tRef').value.trim(), reason_code: $('tReason').value
    }, 'transferMsg');
    await showTransferHistory(`บันทึกใบย้ายสินค้า ${result.reference} แล้ว (${items.length} รายการ)`);
    await loadLocations();
  } catch (error) {
    transferError(error);
  } finally {
    $('transferSubmit').disabled = false;
    $('transferFields').inert = false;
  }
}

async function openTransferForm() {
  if ($('transferSubmit').disabled) return;
  ['tSku','tFrom','tTo','tQty','tRef'].forEach(id => $(id).value = '');
  transferItems = [];
  renderTransferItems();
  transferSkuAuto = false;
  productSearch($('tSku'), transferProducts, editTransferSku, editTransferSku);
  $('tReason').value = 'TRF';
  $('transferMsg').textContent = '';
  $('transferMsg').className = 'msg';
  $('transferHistory').classList.add('hidden');
  $('transferForm').classList.remove('hidden');
  $('pageSub').textContent = 'ย้ายสินค้าระหว่าง Location';
  await Promise.all([loadLocations(), loadTransferSources()]);
  $('tFrom').focus();
}

let transferLots = [], transferInventory = [], transferSourceLoadId = 0;
let transferSkuAuto = false;

async function loadTransferSources() {
  const loadId = ++transferSourceLoadId;
  transferInventory = [];
  $('tFrom').disabled = true;
  $('tFrom').innerHTML = '<option value="">กำลังโหลด Inventory...</option>';
  try {
    const [rows,lots] = await Promise.all([api('/api/inventory'),api('/api/inventory-lots')]);
    if (loadId !== transferSourceLoadId) return;
    transferLots = lots || [];
    transferInventory = (rows || []).filter(row => Number(row.qty) > 0 && row.location?.code);
    updateTransferSources();
  } catch (e) {
    if (loadId !== transferSourceLoadId) return;
    $('tFrom').innerHTML = '<option value="">โหลด Inventory ไม่สำเร็จ</option>';
    $('transferMsg').className = 'msg error';
    $('transferMsg').textContent = e.message;
  }
}

function updateTransferSources() {
  const selected = $('tFrom').value;
  const sku = transferSkuAuto ? '' : $('tSku').value.trim();
  const exact = exactProduct(stockProducts(transferInventory), sku);
  const rows = exact ? transferInventory.filter(row => row.product.sku === exact.sku) : transferInventory;
  const locations = [...new Map(rows.map(row => [row.location.code, row.location])).values()];
  $('tFrom').innerHTML = `<option value="">${locations.length ? 'เลือกต้นทางจาก Inventory' : 'ไม่พบสต็อกคงเหลือ'}</option>` + locations.map(location => {
    const stock = rows.filter(row => row.location.code === location.code).map(row => `${row.product?.sku || '-'}: ${fmt(row.qty)} ${row.product?.unit || ''}`).join(', ');
    return `<option value="${esc(location.code)}">${esc(location.code)} - ${esc(stock)}</option>`;
  }).join('');
  $('tFrom').value = locations.some(location => location.code === selected) ? selected : '';
  $('tFrom').disabled = !locations.length;
  const product = exactProduct(transferProducts(),$('tSku').value);
  const stock = product && transferInventory.find(x => x.location.code===$('tFrom').value && x.product?.sku===product.sku);
  const options = stock ? transferLots.filter(x=>x.product_id===stock.product_id && x.location_id===stock.location_id && x.qty>0) : [];
  $('tLot').innerHTML = '<option value="">อัตโนมัติ · หมดอายุก่อนออกก่อน</option>' + options.map(x=>`<option value="${esc(x.lot_no)}">${esc(x.lot_no)} · ${fmt(x.qty)} · ${dFmt(x.exp_date)}</option>`).join('');
}

function editTransferSku() {
  transferSkuAuto = !!$('tFrom').value;
  updateTransferSources();
}

function transferProducts() {
  const from = $('tFrom').value;
  return stockProducts(transferInventory.filter(row => !from || row.location.code === from));
}

function updateTransferProducts() {
  const products = transferProducts();
  const matching = exactProduct(products, $('tSku').value);
  $('tSku').value = matching?.sku || ($('tFrom').value && products.length === 1 ? products[0].sku : '');
  transferSkuAuto = true;
  updateTransferSources();
}

function showTransferHistory(message = '') {
  $('transferDetail').classList.add('hidden');
  $('transferForm').classList.add('hidden');
  $('transferHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการย้ายสินค้า';
  $('transferHistoryMsg').className = 'msg success';
  $('transferHistoryMsg').textContent = message;
  return loadTransferHistory();
}

const transferPageSize = 10;
let transferPage = 1, transferRows = [], transferHistoryLoadId = 0;

async function loadTransferHistory() {
  const loadId = ++transferHistoryLoadId;
  transferPage = 1;
  transferRows = [];
  $('transferTable').textContent = 'กำลังโหลดประวัติการย้ายสินค้า...';
  try {
    // Each transfer has two movements; show its outgoing movement once.
    const rows = await historyData('transferTable', '/api/movements?type=TRANSFER_OUT&documents=1');
    if (loadId !== transferHistoryLoadId) return;
    transferRows = rows || [];
    renderTransferPage();
  } catch (e) {
    if (loadId !== transferHistoryLoadId) return;
    $('transferTable').textContent = 'ไม่สามารถโหลดประวัติการย้ายสินค้า: ' + e.message;
  }
}

function renderTransferPage() {
  renderMovementDocuments('transferTable', transferRows, transferPage, transferPageSize, page => { transferPage = page; }, 'ใบย้ายสินค้า', showTransferHistory);
}

function changeTransferPage(direction) {
  transferPage += direction;
  renderTransferPage();
}
let adjustmentItems = [];

function readAdjustmentItem() {
  const input = $('aSku').value.trim();
  const sku = exactProduct(adjustmentProducts, input)?.sku || input;
  const location_code = $('aLoc').value;
  const qty = Number($('aQty').value);
  if (!sku || !location_code || !Number.isSafeInteger(qty) || qty <= 0) {
    throw new Error('ระบุสินค้า Location และจำนวนเต็มตั้งแต่ 1 ขึ้นไป');
  }
  return {sku, location_code, qty, direction:$('aDirection').value, lot_no:$('aLot').value.trim()};
}

function renderAdjustmentItems() {
  const names = new Map(adjustmentProducts.map(p => [p.sku,p.name]));
  $('adjustmentItems').innerHTML = adjustmentItems.length ? `<h4>สินค้าในคำขอ (${adjustmentItems.length} รายการ)</h4>` +
    table(['SKU','สินค้า','Location','Lot','ประเภท','จำนวน','จัดการ'], adjustmentItems.map((x,i) =>
      `<tr><td>${esc(x.sku)}</td><td>${esc(names.get(x.sku)||'-')}</td><td>${esc(x.location_code)}</td>
       <td>${esc(x.lot_no||'-')}</td><td>${badge(x.direction)}</td><td>${quantityEditor("adjustment",i,x.qty)}</td>
       <td><button class="mini" onclick="editLine('adjustment',${i})">แก้ไข</button> <button class="ghost" onclick="removeAdjustmentItem(${i})">ลบ</button></td></tr>`)) : '';
}

function removeAdjustmentItem(i) {
  adjustmentItems.splice(i,1);
  renderAdjustmentItems();
}

function adjustmentError(e) {
  $('adjustmentMsg').className = 'msg error';
  $('adjustmentMsg').textContent = e.message;
}

function addAdjustmentItem() {
  try {
    storeLine(adjustmentItems,readAdjustmentItem());
    renderAdjustmentItems();
    ['aSku','aQty','aLot'].forEach(id => $(id).value = '');
    $('adjustmentMsg').textContent = '';
    $('aSku').focus();
  } catch (e) { adjustmentError(e); }
}

async function submitAdjustment() {
  if ($('adjustmentSubmit').disabled) return;
  try {
    const items = [...adjustmentItems];
    if (!items.length || ['aSku','aQty','aLot'].some(id => $(id).value.trim())) items.push(readAdjustmentItem());
    if (!confirm('ยืนยันส่งคำขอปรับสต็อก '+items.length+' รายการเพื่อรออนุมัติ?')) return;
    $('adjustmentSubmit').disabled = true;
    $('adjustmentForm').inert = true;
    const result = await postAction('/api/adjustments', {
      items, reference:$('aRef').value.trim(), reason_code:$('aReason').value.trim(), note:$('aNote').value.trim()
    },'adjustmentMsg');
    await showAdjustmentHistory(`ส่งคำขอ ${result.reference} แล้ว · ${items.length} รายการ รออนุมัติ`);
  } catch (e) { adjustmentError(e); } finally {
    $('adjustmentSubmit').disabled = false;
    $('adjustmentForm').inert = false;
  }
}

let adjustmentProducts = [];
async function openAdjustmentForm() {
  if ($('adjustmentSubmit').disabled) return;
  ['aSku','aLoc','aLot','aQty','aRef','aNote','aReason'].forEach(id => $(id).value = '');
  adjustmentItems = [];
  renderAdjustmentItems();
  $('aDirection').value = 'IN';
  $('adjustmentMsg').textContent = '';
  $('adjustmentMsg').className = 'msg';
  $('adjustmentHistory').classList.add('hidden');
  $('adjustmentForm').classList.remove('hidden');
  $('pageSub').textContent = 'สร้างคำขอปรับสต็อก';
  adjustmentProducts = [];
  productSearch($('aSku'), () => adjustmentProducts, () => {}, () => $('aLoc').focus());
  try {
    const [products] = await Promise.all([api('/api/products'), loadLocations()]);
    adjustmentProducts = products || [];
  } catch (e) {
    $('adjustmentMsg').className = 'msg error';
    $('adjustmentMsg').textContent = 'โหลดรายการสินค้าไม่สำเร็จ กรุณาระบุ SKU หรือ Barcode';
  }
  $('aSku').focus();
}

function showAdjustmentHistory(message = '') {
  closeAdjustmentDetail();
  $('adjustmentForm').classList.add('hidden');
  $('adjustmentHistory').classList.remove('hidden');
  $('pageSub').textContent = 'รายการคำขอปรับสต็อก';
  $('adjustmentHistoryMsg').className = 'msg success';
  $('adjustmentHistoryMsg').textContent = message;
  return loadAdjustments();
}

const adjustmentPageSize = 10;
let adjustmentRows = [], adjustmentPage = 1, adjustmentLoadId = 0;

async function loadAdjustments(page = 1) {
  const loadId = ++adjustmentLoadId;
  adjustmentRows = [];
  adjustmentPage = page;
  $('adjustmentTable').textContent = 'กำลังโหลดคำขอปรับสต็อก...';
  try {
    const rows = await historyData('adjustmentTable', '/api/adjustments?documents=1');
    if (loadId !== adjustmentLoadId) return;
    adjustmentRows = rows || [];
    renderAdjustmentPage();
  } catch (e) {
    if (loadId !== adjustmentLoadId) return;
    $('adjustmentTable').textContent = 'โหลดคำขอไม่สำเร็จ: ' + e.message;
  }
}

let adjustmentDetailNo = null, adjustmentTrigger;
function closeAdjustmentDetail() {
  if (adjustmentDetailNo!==null) queueMicrotask(()=>adjustmentTrigger?.focus());
  adjustmentDetailNo = null;
  $('adjustmentDetail').classList.add('hidden');
  $('adjustmentHistory').classList.remove('hidden');
  $('pageSub').textContent = 'รายการคำขอปรับสต็อก';
}

function renderAdjustmentPage() {
  const docs = new Map();
  for (const x of adjustmentRows) {
    if (!docs.has(x.document_no)) docs.set(x.document_no, []);
    docs.get(x.document_no).push(x);
  }
  const groups = [...docs.values()];
  const rows = groups.map((lines,i) => {
    const h = lines[0];
    const statuses = [...new Set(lines.map(x => x.status))].map(badge).join(' ');
    const skus = lines.map(x => x.product?.sku).join(', ');
    return `<tr><td data-search-date="${dateSearchValue(h.created_at)}">${dateFmt(h.created_at)}</td>
      <td>${esc(h.document_no)}</td><td>${esc(skus)}</td><td>${lines.length}</td><td>${statuses}</td>
      <td>${esc(h.requested_by||'-')}</td><td><button class="ghost" data-adjustment="${i}">ดูรายละเอียด</button></td></tr>`;
  });
  renderSearchTable('adjustmentTable', table(['วันที่','เอกสาร','SKU','จำนวนรายการ','สถานะ','ผู้ขอ','ดำเนินการ'], rows),
    {page: adjustmentPage, pageSize: adjustmentPageSize, onPage: page => { adjustmentPage = page; }});
  $('adjustmentTable').onclick = event => {
    const button = event.target.closest('button[data-adjustment]');
    if (button) {adjustmentTrigger=button; openAdjustmentDetail(groups[button.dataset.adjustment]); $('adjustmentDetail').querySelector('button').focus();}
  };
  if (adjustmentDetailNo !== null) {
    if (docs.has(adjustmentDetailNo)) openAdjustmentDetail(docs.get(adjustmentDetailNo));
    else closeAdjustmentDetail();
  }
}

function openAdjustmentDetail(lines) {
  adjustmentDetailNo = lines[0].document_no;
  $('adjustmentHistory').classList.add('hidden');
  $('adjustmentDetail').classList.remove('hidden');
  $('pageSub').textContent = 'รายละเอียดคำขอปรับสต็อก';
  $('adjustmentDetailTitle').textContent = 'คำขอ ' + adjustmentDetailNo + ' · ' + lines.length + ' รายการ';
  $('adjustmentDetailNote').textContent = lines[0].note || '';
  const h=lines[0];
  $('adjustmentSummary').innerHTML = [['เอกสาร',h.document_no],['วันที่',dateFmt(h.created_at)],['ผู้ขอ',h.requested_by],['รหัสเหตุผล',h.reason_code]].map(([label,value])=>`<div><small>${label}</small> ${esc(value||'-')}</div>`).join('');
  documentActions('adjustmentDocActions','ใบปรับสต็อก',lines);
  const rows = lines.map(x => {
    const can = me && ['ADMIN','SUPERVISOR'].includes(me.role) && x.status === 'PENDING';
    return `<tr><td data-search-date="${dateSearchValue(x.created_at)}">${dateFmt(x.created_at)}</td><td>${x.line_no}</td><td>${esc(x.product?.sku)} · ${esc(x.product?.name||"-")}</td><td>${esc(x.location?.code)}</td><td>${esc(x.lot_no || "-")}</td><td>${badge(x.direction)}</td><td>${fmt(x.qty)}</td><td>${esc(x.reason_code || '-')}</td><td>${badge(x.status)}</td><td>${esc(x.requested_by || '-')}</td><td>${can ? `<button class="mini" onclick="adjAction('${esc(x.id)}','approve')">อนุมัติ</button> <button class="mini danger" onclick="adjAction('${esc(x.id)}','reject')">ปฏิเสธ</button>` : '-'}</td></tr>`;
  });
  $('adjustmentDetailTable').innerHTML = table(['วันที่','#','สินค้า','Location','Lot','ประเภท','จำนวน','เหตุผล','สถานะ','ผู้ขอ','ดำเนินการ'], rows);
}

function changeAdjustmentPage(direction) {
  adjustmentPage += direction;
  renderAdjustmentPage();
}
let receiveProducts = [], receiveLocations = [], receiveFormLoadId = 0, receiveLineId = 0;

function receiveLocationOptions() {
  return '<option value="">เลือก Location</option>' + receiveLocations.map(location =>
    `<option value="${esc(location.code)}">${esc(location.code)} · ${esc(location.name || location.warehouse_code || '')}</option>`
  ).join('');
}

function updateReceiveItemCount() {
  $('receiveItemCount').textContent = `${$('receiveItems').rows.length} แถว`;
}

function addReceiveItem(focus = true) {
  const skuId = 'receiveSku' + ++receiveLineId;
  $('receiveItems').insertAdjacentHTML('beforeend', `<tr>
    <td><div class="receive-sku-field"><input id="${skuId}" data-field="sku" type="search" placeholder="ชื่อ / SKU / Barcode" aria-label="ค้นหาสินค้า" autocomplete="off">
      <button class="ghost" onclick="openScanner('${skuId}')">สแกน</button></div></td>
    <td data-product-name>–</td>
    <td><select data-field="location" aria-label="Location">${receiveLocationOptions()}</select></td>
    <td><input data-field="qty" type="number" min="1" step="1" inputmode="numeric" aria-label="จำนวนรับ" oninput="updateReceivePreview(this)"></td>
    <td><select data-unit aria-label="หน่วยรับ" disabled onchange="updateReceiveConversion(this)">
      <option value="">เลือกสินค้าก่อน</option></select></td>
    <td><label data-conversion><input data-factor type="number" readonly aria-label="จำนวนหน่วยสต็อกต่อหน่วยรับ"><small></small></label>
      <output data-stock-preview aria-live="polite"></output>
    </td>
    <td><input data-field="lot" aria-label="Lot หรือ Batch"></td>
    <td><input data-field="mfg" type="date" aria-label="วันผลิต"></td>
    <td><input data-field="exp" type="date" aria-label="วันหมดอายุ"></td>
    <td><button class="ghost receive-remove" onclick="removeReceiveItem(this)">ลบแถว</button></td>
  </tr>`);
  const input = $(skuId);
  productSearch(input, () => receiveProducts, () => syncReceiveProduct(input), () => syncReceiveProduct(input));
  updateReceiveItemCount();
  if (focus) $(skuId).focus();
}

function removeReceiveItem(button) {
  const row = button.closest('tr');
  const adjacent = row.nextElementSibling || row.previousElementSibling;
  row.remove();
  updateReceiveItemCount();
  (adjacent?.querySelector('[data-field="sku"]') || $('receiveAddLine')).focus();
}

function syncReceiveProduct(input) {
  const value = input.value.trim();
  const product = value && (receiveProducts.find(product => product.sku === value) ||
    receiveProducts.find(product => product.barcode === value));
  const row = input.closest('tr');
  row.querySelector('[data-product-name]').textContent = product?.name || '–';
  const select = row.querySelector('[data-unit]');
  select.disabled = !product;
  select.dataset.base = product?.unit || '';
  select.replaceChildren(new Option(product?.unit || 'เลือกสินค้าก่อน', select.dataset.base));
  if (product) {
    select.options[0].dataset.factor = '1';
    for (const unit of product.receive_units || []) {
      if (unit.base_unit !== product.unit || unit.code === product.unit) continue;
      const option = new Option(unit.code, unit.code);
      option.dataset.factor = String(unit.factor);
      select.add(option);
    }
  }
  updateReceiveConversion(select);
}

function updateReceiveConversion(select) {
  const label = select.closest('tr').querySelector('[data-conversion]');
  const factor = label.querySelector('input');
  factor.value = select.selectedOptions[0]?.dataset.factor || '';
  label.querySelector('small').textContent = select.dataset.base;
  updateReceivePreview(select);
}

function updateReceivePreview(input) {
  const row = input.closest('tr');
  const unit = row.querySelector('[data-unit]').dataset.base;
  const qty = row.querySelector('[data-field="qty"]').valueAsNumber;
  const factor = row.querySelector('[data-factor]').valueAsNumber;
  const total = qty * factor;
  row.querySelector('[data-stock-preview]').textContent =
    unit && Number.isSafeInteger(qty) && qty > 0 && Number.isSafeInteger(factor) && factor > 0 && Number.isSafeInteger(total) && total > 0
      ? `จำนวนเข้าสต็อก ${total.toLocaleString(undefined, {maximumSignificantDigits: 15})} ${unit}` : '';
}

function readReceiveItems() {
  const items = [];
  Array.from($('receiveItems').rows).forEach((row, index) => {
    const fields = [...row.querySelectorAll('[data-field]')];
    const [sku, location, qty, lot, mfg, exp] = fields.map(field => field.value.trim());
    if (!sku && !location && !qty && !lot && !mfg && !exp) return;
    const amount = Number(qty);
    if (!sku || !location || !Number.isSafeInteger(amount) || amount <= 0) {
      fields[!sku ? 0 : !location ? 1 : 2].focus();
      throw new Error(`แถวที่ ${index + 1} กรุณาระบุ SKU หรือ Barcode, Location และจำนวนเต็มตั้งแต่ 1 ขึ้นไป`);
    }
    if (mfg && exp && exp < mfg) {
      fields[5].focus();
      throw new Error(`แถวที่ ${index + 1} วันหมดอายุต้องไม่ก่อนวันผลิต`);
    }
    const select = row.querySelector('[data-unit]');
    const factor = row.querySelector('[data-factor]');
    const convert = !select.disabled && select.value !== select.dataset.base;
    if (convert && (!Number.isSafeInteger(factor.valueAsNumber) || factor.valueAsNumber <= 0 || !Number.isSafeInteger(amount * factor.valueAsNumber))) {
      select.focus();
      throw new Error(`แถวที่ ${index + 1} กรุณาตรวจสอบอัตราแปลงใน Product Master`);
    }
    items.push({
      sku, location_code: location, qty: amount, lot_no: lot,
      unit: select.value, unit_factor: convert ? factor.valueAsNumber : 1,
      ...(mfg && {mfg_date: mfg + 'T00:00:00Z'}),
      ...(exp && {exp_date: exp + 'T00:00:00Z'})
    });
  });
  if (!items.length) throw new Error('กรุณาระบุสินค้าอย่างน้อยหนึ่งรายการ');
  return items;
}

async function submitReceive() {
  if ($('receiveSubmit').disabled) return;
  try {
    const items = readReceiveItems();
    if (!confirm('ยืนยันรับสินค้า '+items.length+' รายการเข้าสต็อกทันที?')) return;
    $('receiveSubmit').disabled = true;
    $('receiveFields').inert = true;
    const result = await postAction('/api/receive', {
      items,
      supplier_code: $('rSupplier').value,
      reference: $('rRef').value.trim(),
      reason_code: $('rReason').value
    }, 'receiveMsg');
    showReceiveHistory(`บันทึกใบรับสินค้า ${result.reference} แล้ว (${items.length} รายการ)`);
  } catch (error) {
    $('receiveMsg').className = 'msg error';
    $('receiveMsg').textContent = error.message;
  } finally {
    $('receiveSubmit').disabled = false;
    $('receiveFields').inert = false;
  }
}

async function openReceiveForm() {
  if ($('receiveSubmit').disabled) return;
  const loadId = ++receiveFormLoadId;
  receiveProducts = [];
  receiveLocations = [];
  $('rRef').value = '';
  $('rReason').value = 'RCV';
  $('receiveMsg').textContent = '';
  $('receiveItems').replaceChildren();
  $('receiveHistory').classList.add('hidden');
  $('receiveForm').classList.remove('hidden');
  $('pageSub').textContent = 'สร้างใบรับสินค้า';
  addReceiveItem(false);
  const [products, locations] = await Promise.allSettled([
    api('/api/products'), api('/api/locations'), loadReceiveSuppliers(loadId)
  ]);
  if (loadId !== receiveFormLoadId) return;
  if (products.status === 'rejected') {
    $('receiveMsg').className = 'msg error';
    $('receiveMsg').textContent = 'โหลดสินค้าไม่สำเร็จ ใช้ได้เฉพาะหน่วยหลักของสินค้า';
  }
  if (products.status === 'fulfilled') {
    receiveProducts = products.value || [];
    $('receiveItems').querySelectorAll('[data-field="sku"]').forEach(syncReceiveProduct);
  }
  if (locations.status === 'fulfilled') {
    receiveLocations = locations.value || [];
    $('receiveItems').querySelectorAll('[data-field="location"]').forEach(select => {
      select.innerHTML = receiveLocationOptions();
    });
  } else {
    $('receiveMsg').className = 'msg error';
    $('receiveMsg').textContent = 'โหลด Location ไม่สำเร็จ กรุณาเปิดใบรับสินค้าใหม่';
  }
  $('receiveItems').querySelector('[data-field="sku"]')?.focus();
}

async function loadReceiveSuppliers(loadId) {
  $('rSupplier').innerHTML = '<option value="">ไม่ระบุผู้ขาย</option>';
  $('rSupplier').disabled = true;
  $('receiveSupplierHint').textContent = 'กำลังโหลดผู้ขาย...';
  try {
    const suppliers = await api('/api/suppliers');
    if (loadId !== receiveFormLoadId) return;
    $('rSupplier').innerHTML += (suppliers || []).map(x => `<option value="${esc(x.code)}">${esc(x.code)} - ${esc(x.name)}</option>`).join('');
    $('rSupplier').disabled = false;
    $('receiveSupplierHint').textContent = suppliers?.length ? '' : 'ยังไม่มีผู้ขาย เพิ่มได้ที่ Master Data > Supplier';
  } catch (e) {
    $('receiveSupplierHint').textContent = 'โหลดผู้ขายไม่สำเร็จ: ' + e.message + ' กรุณาปิดแล้วเปิดฟอร์มใหม่';
  }
}

function showReceiveHistory(message = '') {
  $('receiveDetail').classList.add('hidden');
  $('receiveForm').classList.add('hidden');
  $('receiveHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการรับสินค้า';
  $('receiveHistoryMsg').className = 'msg success';
  $('receiveHistoryMsg').textContent = message;
  return loadReceiveHistory();
}

const receivePageSize = 10;
let receivePage = 1, receiveRows = [], receiveLoadId = 0;
const receiveHeaders = ['วันที่รับ','เอกสารอ้างอิง','ผู้ขาย','รายการสินค้า','จำนวนรับรวม','ผู้รับ','ดำเนินการ'];

function groupReceipts(rows) {
  const groups = new Map();
  for (const row of rows) {
    const key = row.history_key || row.document_id || row.receipt_id || (row.reference
      ? JSON.stringify([row.reference, row.created_at?.slice(0, 10), row.supplier_code, row.created_by, row.reason_code, row.note])
      : 'row:' + row.id);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(row);
  }
  return Array.from(groups.values(), lines => {
    const header = lines[0];
    lines.sort((a, b) => (a.receipt_line || 0) - (b.receipt_line || 0));
    const totals = new Map();
    for (const line of lines) {
      const unit = line.receive_unit || line.product?.unit || 'ไม่ระบุหน่วย';
      totals.set(unit, (totals.get(unit) || 0) + Number(line.receive_qty ?? line.qty));
    }
    const total = Array.from(totals, ([unit, qty]) => fmt(qty) + ' ' + unit).join(', ');
    const supplier = [header.supplier_code, header.supplier_name].filter(Boolean).join(' - ') || '-';
    return {header, lines, total, supplier};
  });
}



async function loadReceiveHistory() {
  const loadId = ++receiveLoadId;
  const target = $('receiveTable');
  receivePage = 1;
  receiveRows = [];
  target.textContent = 'กำลังโหลดประวัติการรับสินค้า...';
  try {
    const rows = await historyData('receiveTable', '/api/movements?type=IN&documents=1');
    if (loadId !== receiveLoadId) return;
    receiveRows = groupReceipts(rows || []);
    renderReceivePage();
  } catch (e) {
    if (loadId !== receiveLoadId) return;
    target.textContent = 'ไม่สามารถโหลดประวัติการรับสินค้า: ' + e.message;
  }
}

function renderReceivePage() {
  const rows = receiveRows.map(({header, lines, total, supplier}, index) => {
    const keywords = lines.flatMap(x => [x.product?.sku, x.product?.name, x.product?.barcode,
      x.location?.warehouse_code, x.location?.code, x.lot_no]).join(' ');
    return `<tr><td data-search-date="${dateSearchValue(header.created_at)}">${dateFmt(header.created_at)}</td>
      <td>${esc(header.reference || '-')} ${badge(header.reversed_by?'REVERSED':'SAVED')}</td><td>${esc(supplier)}</td>
      <td>${lines.length} รายการ<span hidden> ${esc(keywords)}</span></td>
      <td>${esc(total)}</td><td>${esc(header.created_by || '-')}</td>
      <td><button class="ghost" onclick="openReceiveDetail(${index}, this)">ดูรายละเอียด</button></td></tr>`;
  });
  renderSearchTable('receiveTable', table(receiveHeaders, rows),
    {page: receivePage, pageSize: receivePageSize, onPage: page => { receivePage = page; }});
}

let receiveDetailTrigger;
function openReceiveDetail(index, trigger) {
  const {header, lines, total, supplier} = receiveRows[index];
  receiveDetailTrigger = trigger;
  documentActions('receiveDocActions', 'ใบรับสินค้า', lines, showReceiveHistory);
  const fields = [['เอกสารอ้างอิง', header.reference], ['วันที่รับ', dateFmt(header.created_at)],
    ['ผู้ขาย', supplier], ['ผู้รับ', header.created_by], ['รหัสเหตุผล', header.reason_code], ['จำนวนรับรวม', total]];
  if (header.note) fields.push(['หมายเหตุ', header.note]);
  $('receiveSummary').innerHTML = fields.map(([label, value]) =>
    `<div><small>${label}</small><div>${esc(value || '-')}</div></div>`).join('');
  $('receiveDetailCount').textContent = `รายการสินค้า (${lines.length} รายการ)`;
  $('receiveDetailTable').innerHTML = table(
    ['#','SKU','Barcode','สินค้า','คลังสินค้า','Location','จำนวนรับ','หน่วยรับ','อัตราแปลง','เข้าสต็อก','Lot / Batch','วันผลิต','วันหมดอายุ'],
    lines.map((x, i) => {
      const cells = [i + 1, x.product?.sku, x.product?.barcode, x.product?.name, x.location?.warehouse_code,
        x.location?.code, fmt(x.receive_qty ?? x.qty), x.receive_unit || x.product?.unit, x.unit_factor || 1,
        fmt(x.qty) + ' ' + (x.base_unit || x.product?.unit || ''), x.lot_no, dFmt(x.mfg_date), dFmt(x.exp_date)];
      return `<tr>${cells.map(value => `<td>${esc(value || '-')}</td>`).join('')}</tr>`;
    }));
  $('receiveHistory').classList.add('hidden');
  $('receiveDetail').classList.remove('hidden');
  $('pageSub').textContent = 'รายละเอียดใบรับสินค้า';
  $('receiveBack').focus();
}

function closeReceiveDetail() {
  $('receiveDetail').classList.add('hidden');
  $('receiveHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการรับสินค้า';
  receiveDetailTrigger?.focus();
}
let issueInventory = [], issueLots = [], issueLoading = false, issueSaving = false, issueLoadId = 0;

async function loadIssueInventory() {
  const loadId = ++issueLoadId;
  issueLoading = true;
  updateIssueAvailable();
  try {
    const [inventory, lots] = await Promise.all([api('/api/inventory'), api('/api/inventory-lots')]);
    if (loadId !== issueLoadId) return false;
    issueInventory = inventory || [];
    issueLots = lots || [];
    issueLoading = false;
    updateIssueLocations();
    return true;
  } catch (e) {
    if (loadId !== issueLoadId) return false;
    issueInventory = [];
    issueLots = [];
    issueLoading = false;
    updateIssueLocations();
    $('issueMsg').className = 'msg error';
    $('issueMsg').textContent = e.message;
    return false;
  }
}

let issueChoices = [], issueChoiceKey = '';

function updateIssueLocations() {
  const field = $('iLoc'), selected = field.value;
  const locations = [...new Map(issueInventory.filter(x => Number(x.qty) > 0).map(x => [x.location.code, x.location])).values()].sort((a,b) => a.code.localeCompare(b.code));
  field.innerHTML = '<option value="">เลือก Location ที่ต้องการเบิก</option>' + locations.map(x => `<option value="${esc(x.code)}">${esc(x.code)} — ${esc(x.name)} (${esc(x.warehouse_code)})</option>`).join('');
  field.value = locations.some(x => x.code === selected) ? selected : locations.length === 1 ? locations[0].code : '';
  field.disabled = !locations.length || issueLoading || issueSaving;
  updateIssueItems();
}

function availableIssueStock() {
  return issueInventory.filter(x => x.location.code === $('iLoc').value && Number(x.qty) > 0);
}

function filterIssueProducts(product) {
  const products = stockProducts(availableIssueStock());
  const matches = product ? [product] : matchProducts(products, $('iSku').value);
  updateIssueItems(new Set(matches.map(p => p.sku)));
}

function updateIssueItems(skus = null) {
  if (!skus) $('iSku').value = '';
  const previous = issueChoiceKey;
  issueChoices = [];
  for (const stock of availableIssueStock()) {
    if (skus && !skus.has(stock.product.sku)) continue;
    const fifo=$('issueRotation')?.value==='FIFO';
    const lots = issueLots.filter(x => x.product_id === stock.product_id && x.location_id === stock.location_id && Number(x.qty) > 0)
      .sort((a,b)=>(fifo?0:(a.exp_date||'9999').localeCompare(b.exp_date||'9999')) ||
        (a.received_at||'9999').localeCompare(b.received_at||'9999') || a.lot_no.localeCompare(b.lot_no));
    for (const lot of lots) issueChoices.push({key: lot.id, stock, lot: lot.lot_no, expiry: lot.exp_date, qty: Math.min(Number(stock.qty),Number(lot.qty))});
    const untracked = Number(stock.qty) - lots.reduce((sum,x) => sum + Number(x.qty),0);
    if (untracked > 0) issueChoices.push({key: stock.id, stock, lot: '', expiry: null, qty: untracked});
  }
  if (!issueChoices.some(x => x.key === issueChoiceKey)) issueChoiceKey = issueChoices.length === 1 ? issueChoices[0].key : '';
  if (issueChoiceKey !== previous) { $('iQty').value = '1'; issueDirty = false; }
  $('issueItems').innerHTML = !$('iLoc').value ? '<p>เลือก Location เพื่อดูสินค้าที่เบิกได้</p>' : table(['เลือก','สินค้า','Lot','หมดอายุ','คงเหลือ'], issueChoices.map((x,i) => `<tr><td><input type="radio" name="issueChoice" aria-label="${esc(x.stock.product.sku + ' ' + (x.lot || 'ไม่ระบุ Lot'))}" ${x.key === issueChoiceKey ? 'checked' : ''} onchange="selectIssueItem(${i})" style="width:auto"></td><td>${esc(x.stock.product.sku)}<br>${esc(x.stock.product.name)}</td><td>${esc(x.lot || 'ไม่มี Lot')}</td><td data-search-date="${dateSearchValue(x.expiry)}">${dFmt(x.expiry)}</td><td>${fmt(x.qty)} ${esc(x.stock.product.unit)}</td></tr>`));
  updateIssueAvailable();
}

function selectIssueItem(index) {
  issueDirty = true;
  issueChoiceKey = issueChoices[index]?.key || '';
  $('iQty').value = '1';
  updateIssueAvailable();
}

function selectedIssueItem() { return issueChoices.find(x => x.key === issueChoiceKey); }

function updateIssueAvailable() {
  const item = selectedIssueItem(), qty = Number($('iQty').value);
  const valid = item && Number.isSafeInteger(qty) && qty > 0 && qty <= item.qty;
  $('iQty').max = String(item?.qty || 0);
  $('iQty').disabled = !item || issueLoading || issueSaving;
  $('iLoc').disabled = issueLoading || issueSaving || !issueInventory.some(x => Number(x.qty)>0);
  $('iSku').disabled = $('iSkuScan').disabled = issueLoading || issueSaving || !$('iLoc').value;
  document.querySelectorAll('[name="issueChoice"]').forEach(x => x.disabled = issueLoading || issueSaving);
  $('issueAdd').disabled = issueLoading || issueSaving || !item;
  $('issueSubmit').disabled = issueLoading || issueSaving;
  $('issueSubmit').textContent = issueSaving ? 'กำลังบันทึก...' : issueLoading ? 'กำลังโหลดสต็อก...' : issueLines.length ? 'ยืนยันเบิก ' + issueLines.length + ' รายการ' : 'ยืนยันเบิกสินค้า';
  $('issueAvailable').textContent = issueLoading ? 'กำลังโหลด Inventory...' : !issueInventory.some(x => Number(x.qty)>0) ? 'ไม่มีสินค้าคงเหลือให้เบิก' : !item ? 'เลือก Location และรายการสินค้าเพื่อเบิก' : `เบิกได้สูงสุด ${fmt(item.qty)} ${item.stock.product.unit}${valid ? '' : ' — ระบุจำนวนเต็มตั้งแต่ 1 ขึ้นไป และไม่เกินยอดคงเหลือ'}`;
  $('issueSummary').textContent = item ? `${item.stock.product.name} • ${item.stock.location.code} • Lot: ${item.lot || '-'} • จำนวน ${fmt(qty)} ${item.stock.product.unit}` : '';
  if (item) $('issueSummary').textContent += $('iPurpose').value === 'CUSTOMER' ? ' • ลูกค้า: ' + ($('iCustomer').value ? $('iCustomer').selectedOptions[0].textContent : 'ยังไม่ได้เลือก') : ' • เบิกใช้ภายใน';
}

let issueLines = [], issueDirty = false;
function renderIssueCart() {
  $('issueCart').innerHTML = issueLines.length ? table(['SKU','สินค้า','Location','Lot','จำนวน','หน่วย','จัดการ'],
    issueLines.map((x,i) => `<tr><td>${esc(x.sku)}</td><td>${esc(x.name)}</td><td>${esc(x.location_code)}</td>
      <td>${esc(x.lot_no || '-')}</td><td>${quantityEditor("issue",i,x.qty)}</td><td>${esc(x.unit)}</td>
      <td><button class="mini" onclick="editLine('issue',${i})">แก้ไข</button> <button class="mini danger" onclick="issueLines.splice(${i},1);renderIssueCart()">ลบ</button></td></tr>`)) : '';
  $('issueSubmit').textContent = issueLines.length ? `ยืนยันเบิก ${issueLines.length} รายการ` : 'ยืนยันเบิกสินค้า';
}

function addIssueLine() {
  if (issueLoading || issueSaving) return false;
  const item = selectedIssueItem(), qty = $('iQty').valueAsNumber;
  const fail = message => {
    $('issueMsg').className = 'msg error';
    $('issueMsg').textContent = message;
    return false;
  };
  if (!item) return fail('กรุณาเลือก Location สินค้า และ Lot ที่ต้องการเบิก');
  const previous = issueLines.find(x => x!==editingLine && x.key === item.key);
  if (!Number.isSafeInteger(qty) || qty <= 0) return fail('จำนวนเบิกต้องเป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป');
  if ((previous?.qty || 0) + qty > item.qty)
    return fail('ตรวจสอบจำนวนเบิก รวมในเอกสารได้ไม่เกิน ' + countNumber(item.qty) + ' ' + item.stock.product.unit);
  if (previous && editingLine) return fail('สินค้านี้มีอยู่แล้ว กรุณาแก้จำนวนในรายการเดิม');
  if (previous) previous.qty += qty;
  else storeLine(issueLines,{key: item.key, sku: item.stock.product.sku, name: item.stock.product.name,
    unit: item.stock.product.unit, location_code: item.stock.location.code, qty, lot_no: item.lot});
  $('issueMsg').textContent = '';
  issueChoiceKey = '';
  $('iQty').value = '';
  $('iSku').value = '';
  updateIssueItems();
  issueChoiceKey = '';
  document.querySelectorAll('[name="issueChoice"]').forEach(r => r.checked = false);
  updateIssueAvailable();
  renderIssueCart();
  $('iSku').focus();
  return true;
}

async function submitIssue() {
  if (issueSaving || issueLoading) return;
  const purpose = $('iPurpose').value;
  const customer = purpose === 'CUSTOMER' ? $('iCustomer').value : '';
  if (purpose === 'CUSTOMER' && !customer) {
    $('issueMsg').className = 'msg error';
    $('issueMsg').textContent = 'กรุณาเลือกลูกค้า';
    $('iCustomer').focus();
    return;
  }
  if ((!issueLines.length || selectedIssueItem() && issueDirty) && !addIssueLine()) return;
  if (!confirm('ยืนยันเบิกสินค้าตามรายการในตาราง ' + issueLines.length + ' รายการ?')) return;
  const body = {items: issueLines.map(({sku,location_code,qty,lot_no}) => ({sku,location_code,qty,lot_no})),
    reference: $('iRef').value.trim(), reason_code:'ISS', note:$('iNote').value.trim(), issue_purpose:purpose, customer_code:customer};
  issueSaving = true;
  $('issueForm').inert = true;
  updateIssueAvailable();
  try {
    const result = await postAction('/api/issue', body, 'issueMsg');
    await showIssueHistory('บันทึกใบเบิก ' + result.reference + ' แล้ว');
  } catch (e) {
    $('issueMsg').textContent = e.message;
  } finally {
    issueSaving = false;
    $('issueForm').inert = false;
    updateIssueAvailable();
  }
}

const issuePageSize = 10;
let issuePage = 1, issueRows = [], issueHistoryLoadId = 0;

async function loadIssueHistory() {
  const loadId = ++issueHistoryLoadId;
  const target = $('issueTable');
  issuePage = 1;
  issueRows = [];
  target.textContent = 'กำลังโหลดประวัติการเบิกสินค้า...';
  try {
    const rows = await historyData('issueTable', '/api/movements?type=OUT&documents=1');
    if (loadId !== issueHistoryLoadId) return;
    issueRows = rows || [];
    renderIssuePage();
  } catch (e) {
    if (loadId !== issueHistoryLoadId) return;
    target.textContent = 'ไม่สามารถโหลดประวัติการเบิกสินค้า: ' + e.message;
  }
}

function renderIssuePage() {
  renderMovementDocuments('issueTable', issueRows, issuePage, issuePageSize, page => { issuePage = page; }, 'ใบเบิกสินค้า', showIssueHistory);
}

function changeIssuePage(direction) {
  issuePage += direction;
  renderIssuePage();
}
async function openIssueForm() {
  if (issueSaving) return;
  issueLines = [];
  issueDirty = false;
  $('iQty').oninput = () => { issueDirty = true; updateIssueAvailable(); };
  renderIssueCart();
  productSearch($('iSku'), () => stockProducts(availableIssueStock()), filterIssueProducts, product => {
    filterIssueProducts(product);
    if (selectedIssueItem()) { issueDirty = true; $('iQty').focus(); }
  });
  issueChoiceKey = '';
  issueChoices = [];
  $('iLoc').value = '';
  $('iQty').value = '1';
  $('iRef').value = '';
  $('iNote').value = '';
  $('iPurpose').value = 'INTERNAL';
  $('iCustomer').value = '';
  updateIssueCustomer();
  $('issueMsg').textContent = '';
  $('issueMsg').className = 'msg';
  $('issueForm').querySelector('details').open = false;
  $('issueHistory').classList.add('hidden');
  $('issueForm').classList.remove('hidden');
  $('pageSub').textContent = 'เบิกสินค้าออก';
  await Promise.all([loadIssueInventory(), loadIssueCustomers()]);
  $('iLoc').focus();
}

function updateIssueCustomer() {
  const required = $('iPurpose').value === 'CUSTOMER';
  $('issueCustomerField').classList.toggle('hidden', !required);
  $('iCustomer').required = required;
  if (!required) $('iCustomer').value = '';
  updateIssueAvailable();
}

async function loadIssueCustomers() {
  $('iCustomer').innerHTML = '<option value="">เลือกลูกค้า</option>';
  $('iCustomer').disabled = true;
  $('issueCustomerHint').textContent = 'กำลังโหลดลูกค้า...';
  try {
    const customers = await api('/api/customers');
    $('iCustomer').innerHTML += (customers || []).map(x => `<option value="${esc(x.code)}">${esc(x.code)} - ${esc(x.name)}</option>`).join('');
    $('iCustomer').disabled = false;
    $('issueCustomerHint').textContent = customers?.length ? '' : 'ยังไม่มีลูกค้า กรุณาเพิ่มที่ Master Data > Customer';
  } catch (e) {
    $('issueCustomerHint').textContent = 'โหลดลูกค้าไม่สำเร็จ: ' + e.message + ' กรุณาปิดแล้วเปิดฟอร์มใหม่';
  }
}

function showIssueHistory(message = '') {
  $('issueDetail').classList.add('hidden');
  $('issueForm').classList.add('hidden');
  $('issueHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการเบิกสินค้า';
  $('issueHistoryMsg').className = 'msg success';
  $('issueHistoryMsg').textContent = message;
  return loadIssueHistory();
}
let countLots = [], countInventory = [], countLocations = [], countProducts = [], countLoading = false, countSaving = false, countLoadId = 0;
let countLines = [];

async function loadCountInventory() {
  const loadId = ++countLoadId;
  countLoading = true;
  updateCountPreview();
  try {
    const [inventory, locations, products, lots] = await Promise.all([api('/api/inventory'), api('/api/locations'), api('/api/products'), api('/api/inventory-lots?include_empty=true')]);
    if (loadId !== countLoadId) return;
    countLots = lots || [];
    countInventory = inventory || [];
    countLocations = locations || [];
    countProducts = products || [];
  } catch (e) {
    if (loadId !== countLoadId) return;
    countLots = []; countInventory = []; countLocations = []; countProducts = [];
    $('stockCountMsg').className = 'msg error';
    $('stockCountMsg').textContent = 'โหลดข้อมูลตรวจนับไม่สำเร็จ: ' + e.message;
  }
  if (loadId !== countLoadId) return;
  countLoading = false;
  renderCountLocations();
}

function renderCountLocations() {
  const selected = $('cLoc').value;
  const found = $('cMode').value === 'found';
  const ids = new Set(countInventory.map(x => x.location_id));
  const locations = countLocations.filter(x => found || ids.has(x.id));
  $('cLoc').innerHTML = '<option value="">เลือก Location</option>' + locations.map(x => `<option value="${esc(x.code)}">${esc(x.code)} - ${esc(x.name)} (${esc(x.warehouse_code)})</option>`).join('');
  $('cLoc').value = locations.some(x => x.code === selected) ? selected : '';
  renderCountProducts();
}

function countProductOptions() {
  const location = countLocations.find(x => x.code === $('cLoc').value);
  if (!location) return [];
  const ids = new Set(countInventory.filter(x => x.location_id === location.id).map(x => x.product_id));
  return countProducts.filter(x => $('cMode').value === 'found' ? !ids.has(x.id) : ids.has(x.id));
}

function renderCountProducts() {
  const selected = $('cSku').value, products = countProductOptions();
  chooseCountProduct(products.find(x => x.sku === selected) || (products.length === 1 ? products[0] : null), false);
}

function chooseCountProduct(product, focus = true) {
  $('cSku').value = product?.sku || '';
  $('cScan').value = product ? `${product.sku} - ${product.name}` : '';
  renderCountLots();
  if (focus && product) $('cQty').focus();
}

function matchProducts(products, text) {
  const query = text.trim().toLocaleLowerCase();
  return products.filter(p => !query || [p.sku, p.name, p.barcode]
    .some(value => value?.toLocaleLowerCase().includes(query)));
}

function exactProduct(products, text) {
  const value = text.trim();
  return value && (products.find(p => p.sku === value) || products.find(p => p.barcode === value));
}

function stockProducts(rows) {
  return [...new Map(rows.filter(x => x.product?.sku).map(x => [x.product.sku, x.product])).values()];
}

// Use a single floating list so the receipt grid's scrolling container cannot clip it.
function productSearch(input, source, changed, picked, selected = () => false) {
  if (input.dataset.productSearch) return;
  input.dataset.productSearch = 'true';
  input.setAttribute('role', 'combobox');
  input.setAttribute('aria-controls', 'productOptions');
  input.setAttribute('aria-autocomplete', 'list');
  input.setAttribute('aria-expanded', 'false');
  let list = $('productOptions');
  if (!list) {
    list = document.createElement('div');
    list.id = 'productOptions';
    list.hidden = true;
    list.setAttribute('role', 'listbox');
    list.setAttribute('aria-label', 'ผลการค้นหาสินค้า');
    list.onmousedown = event => event.preventDefault();
    document.body.append(list);
    const reposition = event => {
      if (list.hidden || event.target === list) return;
      const active = document.activeElement;
      if (active?.dataset.productSearch) position(active);
      else list.hidden = true;
    };
    window.addEventListener('scroll', reposition, true);
    window.addEventListener('resize', reposition);
  }
  function position(field) {
    const rect = field.getBoundingClientRect();
    const width = Math.min(Math.max(300, rect.width), innerWidth - 20);
    const below = innerHeight - rect.bottom;
    const above = below < 180 && rect.top > below;
    Object.assign(list.style, {
      width: width + 'px', left: Math.min(rect.left, innerWidth - width - 10) + 'px',
      top: above ? 'auto' : rect.bottom + 3 + 'px',
      bottom: above ? innerHeight - rect.top + 3 + 'px' : 'auto',
      maxHeight: Math.min(240, (above ? rect.top : below) - 10) + 'px'
    });
  }
  let matches = [], highlight = -1;
  function close() {
    list.hidden = true;
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
    highlight = -1;
  }
  function choose(product) {
    close();
    input.value = product.sku;
    picked(product);
  }
  function show(all = false) {
    matches = matchProducts(source(), all ? '' : input.value);
    highlight = -1;
    input.removeAttribute('aria-activedescendant');
    list.innerHTML = matches.map((p, i) =>
      `<div id="productOption${i}" role="option" data-index="${i}" aria-selected="false"><b>${esc(p.sku)}</b> · ${esc(p.name)}</div>`
    ).join('') || '<div role="status">ไม่พบสินค้า</div>';
    list.onclick = event => {
      const option = event.target.closest('[data-index]');
      if (option) choose(matches[option.dataset.index]);
    };
    position(input);
    list.hidden = false;
    list.scrollTop = 0;
    input.setAttribute('aria-expanded', 'true');
  }
  input.onfocus = () => {
    const all = !!(selected() || exactProduct(source(), input.value));
    if (all) input.select();
    show(all);
  };
  input.onclick = () => { if (list.hidden) show(!!selected()); };
  input.onblur = close;
  input.oninput = () => {
    const exact = exactProduct(source(), input.value);
    if (exact && document.activeElement !== input) return choose(exact);
    changed(exact || null);
    if (document.activeElement === input) show();
  };
  input.onkeydown = event => {
    if (event.isComposing) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      close();
    } else if (event.key === 'Enter') {
      event.preventDefault();
      const match = matches[highlight] || selected() || exactProduct(source(), input.value)
        || (matches.length === 1 && matches[0]);
      if (match) choose(match);
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      if (list.hidden) show(!!selected());
      if (!matches.length) return;
      if (highlight >= 0) list.children[highlight].setAttribute('aria-selected', 'false');
      const step = event.key === 'ArrowDown' ? 1 : -1;
      if (highlight < 0 && step < 0) highlight = 0;
      highlight = (highlight + step + matches.length) % matches.length;
      const option = list.children[highlight];
      option.setAttribute('aria-selected', 'true');
      input.setAttribute('aria-activedescendant', option.id);
      option.scrollIntoView({block: 'nearest'});
    }
  };
}

function renderCountLots() {
  const product = countProducts.find(x => x.sku === $('cSku').value);
  const location = countLocations.find(x => x.code === $('cLoc').value);
  const lots = countLots.filter(x => x.product_id === product?.id && x.location_id === location?.id);
  $('cLot').innerHTML = '<option value="">ยอดรวมทุก Lot (หากยอดต่าง ให้เลือก Lot)</option>' + lots.map(x => `<option value="${esc(x.lot_no)}">${esc(x.lot_no)} — ${fmt(x.qty)}</option>`).join('');
  resetCountQuantity();
}

function resetCountQuantity() {
  $('cQty').value = '';
  updateCountPreview();
}

function countSelection() {
  const product = countProductOptions().find(x => x.sku === $('cSku').value);
  const location = countLocations.find(x => x.code === $('cLoc').value);
  if (!product || !location) return null;
  const stock = countInventory.find(x => x.product_id === product.id && x.location_id === location.id);
  const lot = countLots.find(x => x.product_id === product.id && x.location_id === location.id && x.lot_no === $('cLot').value);
  return {product, location, qty: Number(($('cLot').value ? lot?.qty : stock?.qty) || 0)};
}

function updateCountPreview() {
  const selection = countSelection(), raw = $('cQty').value, qty = Number(raw);
  const busy = countLoading || countSaving;
  $('cMode').disabled = busy;
  $('cLot').disabled = busy || !selection;
  $('cLoc').disabled = busy || $('cLoc').options.length <= 1;
  $('cQty').disabled = busy || !selection;
  $('cScan').disabled = $('countScan').disabled = busy || !$('cLoc').value;
  $('countAdd').disabled = busy || !selection;
  $('countSubmit').disabled = busy || (!countLines.length && !raw.trim());
  $('countSubmit').textContent = countLoading ? 'กำลังโหลด...' : countSaving ? 'กำลังบันทึก...' : 'บันทึกผลตรวจนับ';
  $('countSystem').textContent = selection ? `ยอดในระบบ ${fmt(selection.qty)} ${selection.product.unit}` : !$('cLoc').value ? 'เลือก Location เพื่อเริ่มตรวจนับ (รวมรายการที่ยอดเป็น 0)' : 'ไม่มีสินค้าที่เลือกได้ในรูปแบบนี้ หรือยังไม่ได้เลือกสินค้า';
  $('countDifference').textContent = !selection || !raw.trim() ? '' : !Number.isSafeInteger(qty) || qty < 0 ? 'กรุณาระบุจำนวนเต็มตั้งแต่ 0 ขึ้นไป' : `ผลต่าง ${fmt(qty - selection.qty)} ${selection.product.unit} — ${qty === selection.qty ? 'ยอดตรงกับระบบ' : 'ต้องขออนุมัติปรับยอดก่อนเปลี่ยนสต็อก'}`;
}

function countError(message, field) {
  $('stockCountMsg').className = 'msg error';
  $('stockCountMsg').textContent = message;
  field?.focus();
  return false;
}

function addCountLine() {
  if (countLoading || countSaving) return false;
  const selection = countSelection();
  if (!selection) return countError('กรุณาเลือก Location และสินค้า', $('cLoc').value ? $('cScan') : $('cLoc'));
  const {product, location, qty} = selection;
  const counted = $('cQty').valueAsNumber;
  const lot = $('cLot').value;
  if (!Number.isSafeInteger(counted) || counted < 0) return countError('กรุณากรอกจำนวนเต็มตั้งแต่ 0 ขึ้นไป', $('cQty'));
  if (countLines.some(x => x!==editingLine && x.product.id === product.id && x.location.id === location.id &&
      (!lot || !x.lot_no || x.lot_no === lot))) {
    return countError('ตรวจนับซ้ำ หรือเลือกยอดรวมและราย Lot ของสินค้าเดียวกันใน Location นี้แล้ว', $('cLot'));
  }
  if (!lot && counted !== qty && countLots.some(x => x.product_id === product.id && x.location_id === location.id && x.qty > 0)) {
    return countError('ยอดต่างจากระบบ กรุณาเลือก Lot ที่ตรวจนับ', $('cLot'));
  }
  storeLine(countLines,{product, location, unit: product.unit, lot_no: lot, system_qty: qty, counted_qty: counted, difference: counted - qty});
  $('stockCountMsg').textContent = '';
  renderCountLines();
  chooseCountProduct(null, false);
  $('cScan').focus();
  return true;
}

function removeCountLine(index) {
  if (countSaving) return;
  countLines.splice(index, 1);
  renderCountLines();
  updateCountPreview();
}

function countTotals(lines) {
  const different = lines.filter(x => x.difference !== 0).length;
  return `${lines.length} รายการ · ตรงกัน ${lines.length - different} · มีผลต่าง ${different}`;
}

function countNumber(value) {
  return Number(value).toLocaleString(undefined, {maximumSignificantDigits: 15});
}

function countItemsTable(lines, detail = false) {
  const headers = ['#','SKU','สินค้า','Location','Lot','หน่วย','ยอดในระบบ','นับได้จริง','ผลต่าง'];
  if (detail) headers.push('สถานะ');
  headers.push('ดำเนินการ');
  return table(headers, lines.map((x, index) => {
    const values = [index + 1, x.product?.sku, x.product?.name, x.location?.code, x.lot_no || '-',
      x.unit || x.product?.unit, countNumber(x.system_qty), countNumber(x.counted_qty)];
    const diff = x.difference;
    const canReview = detail && hasMenu('adjustment') && x.adjustment_id && x.status === 'PENDING_APPROVAL' && ['ADMIN','SUPERVISOR'].includes(me?.role);
    let actions = '-';
    if (!detail) actions = `<button class="mini" onclick="editLine('count',${index})">แก้ไข</button> <button class="mini danger" onclick="removeCountLine(${index})">ลบ</button>`;
    else if (canReview) actions = `<button class="mini" onclick="reviewCountLine(${index},'approve')">อนุมัติ</button>
      <button class="mini danger" onclick="reviewCountLine(${index},'reject')">ปฏิเสธ</button>`;
    return `<tr>${values.map((v,i) => `<td>${!detail&&i===7?quantityEditor('count',index,x.counted_qty):esc(v)}</td>`).join('')}
      <td class="${diff < 0 ? 'count-short' : diff > 0 ? 'count-over' : ''}">${diff > 0 ? '+' : ''}${countNumber(diff)}</td>
      ${detail ? '<td>' + badge(x.status) + '</td>' : ''}<td>${actions}</td></tr>`;
  }));
}

function renderCountLines() {
  $('countLineSummary').textContent = countTotals(countLines);
  $('countLineTable').innerHTML = countLines.length ? countItemsTable(countLines) : '<div class="empty">ยังไม่มีรายการตรวจนับ</div>';
}

async function submitStockCount() {
  if (countLoading || countSaving) return;
  if (($('cQty').value || $('cQty').validity.badInput || !countLines.length) && !addCountLine()) return;
  if (!confirm('ยืนยันบันทึกใบตรวจนับ ' + countTotals(countLines) + '\nส่งรายการที่มีผลต่างให้อนุมัติแยกรายการ')) return;
  const items = countLines.map(x => ({
    sku: x.product.sku, location_code: x.location.code, lot_no: x.lot_no,
    system_qty: x.system_qty, counted_qty: x.counted_qty
  }));
  countSaving = true;
  $('countForm').inert = true;
  updateCountPreview();
  try {
    const result = await postAction('/api/stock-count', {
      items, reference: $('cRef').value.trim(), reason_code: $('cReason').value.trim()
    }, 'stockCountMsg');
    await showCountHistory(`บันทึกใบตรวจนับ ${result.document_no} แล้ว · ${countTotals(countLines)}`);
  } catch (e) {
    countError(e.message);
  } finally {
    countSaving = false;
    $('countForm').inert = false;
    updateCountPreview();
  }
}

async function openCountForm() {
  if (countSaving) return;
  productSearch($('cScan'), countProductOptions, product => {
    $('cSku').value = product?.sku || '';
    renderCountLots();
  }, chooseCountProduct, () => countSelection()?.product);
  countLines = [];
  renderCountLines();
  $('countAuthor').textContent = [me?.username || me?.name, new Date().toLocaleDateString('th-TH')].join(' · ');
  $('cMode').value = 'inventory';
  ['cLoc','cSku','cLot','cQty','cRef','cScan'].forEach(id => $(id).value = '');
  $('cReason').value = 'CNT';
  $('stockCountMsg').textContent = '';
  $('stockCountMsg').className = 'msg';
  $('countHistory').classList.add('hidden');
  $('countForm').classList.remove('hidden');
  $('pageSub').textContent = 'ตรวจนับสินค้า';
  await loadCountInventory();
  $('cLoc').focus();
}

function showCountHistory(message = '') {
  $('countDetail').classList.add('hidden');
  $('countForm').classList.add('hidden');
  $('countHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการตรวจนับสินค้า';
  $('countHistoryMsg').className = 'msg success';
  $('countHistoryMsg').textContent = message;
  return loadStockCounts();
}

const countHistoryPageSize = 10;
let countHistoryRows = [], countHistoryPage = 1, countHistoryLoadId = 0;

async function loadStockCounts() {
  const loadId = ++countHistoryLoadId;
  countHistoryRows = [];
  countHistoryPage = 1;
  $('stockCountTable').textContent = 'กำลังโหลดประวัติการตรวจนับ...';
  try {
    const rows = await historyData('stockCountTable', '/api/stock-counts');
    if (loadId !== countHistoryLoadId) return;
    countHistoryRows = groupCountDocuments(rows || []);
    renderCountHistory();
  } catch (e) {
    if (loadId !== countHistoryLoadId) return;
    $('stockCountTable').textContent = 'ไม่สามารถโหลดประวัติการตรวจนับ: ' + e.message;
  }
}

let activeCountDocument = null;

function groupCountDocuments(rows) {
  const documents = new Map();
  for (const row of rows) {
    if (!documents.has(row.document_no)) documents.set(row.document_no, []);
    documents.get(row.document_no).push(row);
  }
  return Array.from(documents.values(), lines => lines.sort((a, b) => a.line_no - b.line_no));
}

function countDocumentStatus(lines) {
  if (lines.some(x => x.status === 'PENDING_APPROVAL')) return 'PENDING_APPROVAL';
  if (lines.some(x => x.status === 'REJECTED')) return lines.some(x => x.status === 'COMPLETED') ? 'PARTIALLY_REJECTED' : 'REJECTED';
  return 'COMPLETED';
}

function renderCountHistory() {
  const rows = countHistoryRows.map((lines, index) => {
    const header = lines[0];
    const different = lines.filter(x => x.difference !== 0).length;
    const keywords = lines.flatMap(x => [x.product?.sku, x.product?.name, x.product?.barcode, x.location?.code, x.lot_no]).join(' ');
    return `<tr><td data-search-date="${dateSearchValue(header.created_at)}">${dateFmt(header.created_at)}</td>
      <td>${esc(header.document_no)}</td><td>${lines.length}<span hidden> ${esc(keywords)}</span></td>
      <td>${lines.length - different}</td><td>${different}</td><td>${badge(countDocumentStatus(lines))}</td>
      <td>${esc(header.created_by)}</td><td><button class="ghost" onclick="openCountDetail(${index},this)">ดูรายละเอียด</button></td></tr>`;
  });
  renderSearchTable('stockCountTable', table(['วันที่นับ','เอกสาร','รายการสินค้า','ตรงกัน','มีผลต่าง','สถานะ','ผู้ตรวจนับ','ดำเนินการ'], rows),
    {page: countHistoryPage, pageSize: countHistoryPageSize, onPage: page => { countHistoryPage = page; }});
}

let countTrigger;
function openCountDetail(index,trigger) {
  countTrigger=trigger;
  activeCountDocument = countHistoryRows[index];
  documentActions('countDocActions','ใบตรวจนับ',activeCountDocument);
  $('countHistory').classList.add('hidden');
  $('countDetail').classList.remove('hidden');
  $('pageSub').textContent = 'รายละเอียดใบตรวจนับ';
  $('countDetailMsg').textContent = '';
  renderCountDetail();
  $('countDetail').querySelector('button').focus();
}

function renderCountDetail() {
  const lines = activeCountDocument;
  const header = lines[0];
  const fields = [['เลขที่เอกสาร', header.document_no], ['วันที่นับ', dateFmt(header.created_at)],
    ['ผู้ตรวจนับ', header.created_by], ['เหตุผล', header.reason_code], ['สถานะ', statusText(countDocumentStatus(lines))],
    ['ผลตรวจนับ', countTotals(lines)]];
  $('countSummary').innerHTML = fields.map(([label, value]) =>
    `<div><small>${label}</small><div>${esc(value || '-')}</div></div>`).join('');
  $('countDetailTable').innerHTML = countItemsTable(lines, true);
}

function closeCountDetail() {
  queueMicrotask(()=>countTrigger?.focus());
  activeCountDocument = null;
  $('countDetail').classList.add('hidden');
  $('countHistory').classList.remove('hidden');
  $('pageSub').textContent = 'ประวัติการตรวจนับสินค้า';
}

async function reviewCountLine(index, action) {
  const lines = activeCountDocument;
  const line = lines[index];
  const verb = action === 'approve' ? 'อนุมัติปรับสต็อก' : 'ปฏิเสธการปรับสต็อก';
  if (!confirm(`${verb} ${line.product.sku} · ${line.location.code} · Lot ${line.lot_no || '-'}\n${countNumber(line.system_qty)} → ${countNumber(line.counted_qty)} ${line.unit || line.product.unit}`)) return;
  $('countDetailTable').inert = true;
  const message = $('countDetailMsg');
  try {
    const review = await api('/api/adjustments/' + encodeURIComponent(line.adjustment_id) + '/' + action, {method:'POST'});
    line.review = review.data;
    line.status = action === 'approve' ? 'COMPLETED' : 'REJECTED';
    loadDashboard();
    if (countHistoryRows.includes(lines)) renderCountHistory();
    if (activeCountDocument === lines) {
      documentActions('countDocActions','ใบตรวจนับ',lines);
      renderCountDetail();
      message.className = 'msg success';
      message.textContent = verb + 'แล้ว';
    }
  } catch (e) {
    if (activeCountDocument === lines) {
      message.className = 'msg error';
      message.textContent = e.message;
    }
  } finally {
    $('countDetailTable').inert = false;
  }
}
