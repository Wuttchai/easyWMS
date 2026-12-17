// Older local drafts remain available until migrated or posted.
const forms = {
  receive: {open:openReceiveForm, url:'receive', fields:['rRef','rReason','rSupplier']},
  issue: {open:openIssueForm, url:'issue', fields:['iRef','iPurpose','iCustomer','iNote','iLoc','iSku','iQty']},
  transfer: {open:openTransferForm, url:'transfer', fields:['tRef','tReason','tFrom','tTo','tSku','tQty','tLot']},
  adjustment: {open:openAdjustmentForm, url:'adjustments', fields:['aRef','aReason','aNote','aLoc','aDirection','aSku','aQty','aLot']},
  count: {open:openCountForm, url:'stock-count', fields:['cRef','cReason','cMode','cLoc','cSku','cScan','cLot','cQty']}
};
let currentDocument, noticeTimer;
function resetDocumentSession(){
  if (currentDocument) endEdit(currentDocument.kind);
  currentDocument=null;
  historyControls.forEach(state=>{
    state.filter={};
    state.owner=null;
    state.offset=0;
    state.prev.form.querySelectorAll('input').forEach(input=>{input.value='';input.min='';});
  });
  tableSearchStates.clear();
}
function documentNotice(message, error=false) {
  let box=$('documentNotice');
  if (!box) {
    box=document.createElement('div');
    box.id='documentNotice';
    box.setAttribute('role','status');
    document.body.append(box);
  }
  box.textContent=message;
  box.className=error?'error':'';
  box.hidden=false;
  clearTimeout(noticeTimer);
  noticeTimer=setTimeout(()=>box.hidden=true,4500);
}

function documentTotals(lines) {
  const units=new Map(), skus=new Set();
  for (const x of lines) {
    const unit=x.unit||x.base_unit||x.product?.unit||'ไม่ระบุหน่วย';
    skus.add(x.product?.sku||x.sku);
    units.set(unit,(units.get(unit)||0)+Number(x.counted_qty??x.qty));
  }
  return lines.length+' รายการ · '+skus.size+' SKU · รวม '+[...units].map(([unit,n])=>countNumber(n)+' '+unit).join(' / ');
}

function documentFacts(lines) {
  const h=lines[0];
  const events=['สร้างโดย '+(h.requested_by||h.created_by||'-')+' · '+dateFmt(h.created_at)];
  if (h.reversed_by) events.push('กลับรายการ '+h.reversed_by+' โดย '+(h.reversal_user||'-')+' · '+dateFmt(h.reversal_time));
  for (const x of lines) {
    const review=x.review||x;
    if (review.approved_by) events.push([x.product?.sku,statusText(review.status),review.approved_by,dateFmt(review.approved_at)].join(' · '));
  }
  return '<section class="document-facts"><strong>'+esc(documentTotals(lines))+'</strong>'+
    events.map(v=>'<div>'+esc(v)+'</div>').join('')+'</section>';
}

function draftKey(kind) {return 'easywms:draft:1:'+me.id+':'+kind;}
function linesOf(kind) {
  switch (kind) {
    case 'transfer': return transferItems;
    case 'adjustment': return adjustmentItems;
    case 'issue': return issueLines;
    case 'count': return countLines;
    case 'receive': return [...$('receiveItems').rows].map(row=>({
      fields:[...row.querySelectorAll('[data-field]')].map(f=>f.value),
      unit:row.querySelector('[data-unit]').value
    }));
  }
}
function captureForm(kind) {
  return JSON.stringify({fields:Object.fromEntries(forms[kind].fields.map(id=>[id,$(id).value])),
    lines:linesOf(kind),choice:kind==='issue'?issueChoiceKey:undefined,dirty:kind==='issue'?issueDirty:undefined});
}
function changedForm(){
  const d=currentDocument;
  return d && d.baseline!==undefined && d.baseline!==captureForm(d.kind);
}
async function saveDraft(auto=false) {
  const d=currentDocument;
  if (!d || d.baseline===undefined || d.saving || editingLine || d.restoreFailed) return;
  if(auto && (d.paused || !changedForm() || $(d.kind+'Form').inert)) return;
  try {
    const invalid=[...$(d.kind+'Form').querySelectorAll('input[type=number]:not([readonly])')].find(field=>
      field.validity.badInput || (field.value!=='' && (!Number.isSafeInteger(field.valueAsNumber) || field.valueAsNumber<Number(field.min))));
    if (invalid) {
      if(auto)return;
      invalid.focus();
      documentNotice('กรุณาระบุจำนวนเต็มตั้งแต่ '+invalid.min+' ขึ้นไปก่อนบันทึกร่าง',true);
      return;
    }
    const saved=captureForm(d.kind);
    d.saving=true;
    const title=$(forms[d.kind].fields[0]).value.trim().slice(0,120);
    const result=await draftRequest(d.kind,d.row,{title,payload:saved});
    if(currentDocument!==d)return;
    d.row=result;
    d.paused=false;
    d.baseline=saved;
    d.loaded=saved;
    clearLegacy(d);
    refreshDrafts(d.kind);
    draftButtons[d.kind].save.textContent='บันทึกร่าง ✓ '+new Date().toLocaleTimeString('th-TH');
    if(!auto)documentNotice('บันทึกร่างแล้ว · ยังไม่เปลี่ยนสต็อก');
  } catch(e) {
    d.paused=true;
    documentNotice('บันทึกร่างไม่ได้ · '+e.message,true);
  } finally {d.saving=false;}
}
function restoreDraft(kind,saved) {
  const {fields,lines,choice,dirty}=JSON.parse(saved);
  const set=(...ids)=>ids.forEach(id=>$(id).value=fields[id]||'');
  set(...forms[kind].fields);
  if (kind==='receive') {
    $('receiveItems').replaceChildren();
    for (const item of lines) {
      addReceiveItem(false);
      const row=$('receiveItems').lastElementChild;
      row.querySelectorAll('[data-field]').forEach((el,i)=>el.value=item.fields[i]);
      syncReceiveProduct(row.querySelector('[data-field=sku]'));
      const unit=row.querySelector('[data-unit]');
      unit.value=item.unit;
      updateReceiveConversion(unit);
      if ((item.unit && !unit.value) || (item.fields[1] && !row.querySelector('[data-field=location]').value))
        throw Error('หน่วยหรือจุดเก็บของร่างเปลี่ยนไป กรุณาตรวจสอบ');
    }
  } else if (kind==='issue') {
    issueLines=lines;
    updateIssueCustomer();
    updateIssueItems();
    set('iSku','iCustomer');
    filterIssueProducts();
    issueChoiceKey=choice;
    issueDirty=dirty;
    set('iQty');
    renderIssueCart();
    updateIssueAvailable();
    $('issueForm').querySelector('details').open=true;
  } else if (kind==='transfer') {
    transferItems=lines;
    updateTransferSources();
    set('tLot');
    renderTransferItems();
  } else if (kind==='adjustment') {
    adjustmentItems=lines;
    renderAdjustmentItems();
  } else {
    countLines=lines;
    renderCountLocations();
    set('cLoc','cSku','cScan');
    renderCountLots();
    set('cLot','cQty');
    renderCountLines();
    updateCountPreview();
  }
  for (const id of forms[kind].fields) {
    if (fields[id] && !$(id).value) throw Error('ข้อมูลร่างบางส่วนเปลี่ยนไป กรุณาตรวจสอบ '+id);
  }
}
async function beginDocument(kind,resume=null) {
  const d={kind,key:draftKey(kind)};
  draftButtons[kind].save.textContent='บันทึกร่าง';
  $(kind+'Preview').hidden=true;
  endEdit(kind);
  currentDocument=d;
  const form=$(kind+'Form');
  form.inert=true;
  try {
    await forms[kind].open();
    if (currentDocument!==d) return;
    d.baseline=captureForm(kind);
    if (resume) {
      const saved=resume.payload;
      if (saved) {
        restoreDraft(kind,saved);
        if(resume.id)d.row=resume;
        else d.legacy=saved;
        d.loaded=saved;
        d.baseline=captureForm(kind);
      }
    }
  } catch(e) {d.restoreFailed=true;documentNotice(e.message,true);}
  finally {form.inert=false;}
  if (currentDocument!==d) return;
  const canRead=['inventory','issue','transfer','stockcount'].some(hasMenu);
  try {
    d.stock=kind==='count'?countInventory:kind==='issue'?issueInventory:kind==='transfer'?transferInventory:
      canRead?(await api('/api/inventory')||[]):null;
  } catch {d.stock=null;}
  if (currentDocument===d) {
    showPreview();
    $(kind+'Form').querySelector('input:not([type=hidden]):not(:disabled),select:not(:disabled)')?.focus();
  }
}
function finishDocument(url) {
  const d=currentDocument;
  if (!d || '/api/'+forms[d.kind].url!==url) return;
  currentDocument=null;
  clearLegacy(d);
  refreshDrafts(d.kind);
  refreshAlerts();
}


function endEdit(kind) {
  editingLine=null;
  if (kind==='receive') return;
  const add=$(kind+'Add');
  add.textContent='+ เพิ่มรายการ';
  $(kind+'CancelEdit')?.remove();
  $(kind+'Submit').previousElementSibling.disabled=false;
  lineTable(kind).inert=false;
}
function lineTable(kind) {
  return $(({issue:'issueCart',count:'countLineTable',transfer:'transferItems',adjustment:'adjustmentItems'})[kind]);
}
function editLine(kind,i) {
  if (editingLine) return;
  const x=linesOf(kind)[i];
  const saved=captureForm(kind);
  const pending={adjustment:['aSku','aLot','aQty'],transfer:['tSku','tLot','tQty'],count:['cQty'],issue:['iSku']}[kind];
  if ((pending.some(id=>$(id).value.trim()) || (kind==='issue' && issueDirty && selectedIssueItem())) &&
      !confirm('กำลังกรอกรายการใหม่ ต้องการแทนที่ด้วยรายการที่จะแก้ไขหรือไม่?')) return;
  if (kind==='adjustment') {
    $('aLoc').value=x.location_code;
    $('aSku').value=x.sku;
    $('aLot').value=x.lot_no;
    $('aQty').value=x.qty;
    $('aDirection').value=x.direction;
  } else if(kind==='transfer') {
    $('tSku').value='';
    transferSkuAuto=true;
    updateTransferSources();
    $('tFrom').value=x.from_location;
    $('tTo').value=x.to_location;
    $('tSku').value=x.sku;
    updateTransferSources();
    $('tLot').value=x.lot_no||'';
    $('tQty').value=x.qty;
  } else if(kind==='issue') {
    $('iLoc').value=x.location_code;
    issueChoiceKey=x.key;
    updateIssueItems();
    $('iQty').value=x.qty;
    issueDirty=true;
    updateIssueAvailable();
  } else {
    $('cMode').value=countInventory.some(s=>s.product_id===x.product.id && s.location_id===x.location.id)?'inventory':'found';
    renderCountLocations();
    $('cLoc').value=x.location.code;
    chooseCountProduct(x.product,false);
    $('cLot').value=x.lot_no;
    $('cQty').value=x.counted_qty;
    updateCountPreview();
  }
  editingLine=x;
  lineTable(kind).inert=true;
  const add=$(kind+'Add');
  add.textContent='บันทึกการแก้ไขรายการที่ '+(i+1);
  add.insertAdjacentHTML('afterend','<button class="ghost" id="'+kind+'CancelEdit">ยกเลิกการแก้ไข</button>');
  $(kind+'CancelEdit').onclick=()=>{
    endEdit(kind);
    restoreDraft(kind,saved);
    showPreview();
  };
  $(kind+'Submit').previousElementSibling.disabled=true;
  $(({adjustment:'aSku',issue:'iLoc',transfer:'tFrom',count:'cLoc'})[kind]).focus();
  showPreview();
}

function quantityEditor(kind,index,qty) {
  return `<input class="line-qty" type="number" min="${kind==='count'?0:1}" step="1" inputmode="numeric" aria-label="แก้ไขจำนวนรายการที่ ${index+1}" value="${Number(qty)}" onchange="editQuantity('${kind}',${index},this)">`;
}
function editQuantity(kind,index,field) {
  const x=linesOf(kind)[index], n=field.valueAsNumber;
  const reject=message=>{
    field.value=kind==='count'?x.counted_qty:x.qty;
    documentNotice(message,true);
  };
  if (!Number.isSafeInteger(n)||n<0||(kind!=='count'&&!n)) return reject(kind==='count'?'กรุณาระบุจำนวนเต็มตั้งแต่ 0 ขึ้นไป':'กรุณาระบุจำนวนเต็มตั้งแต่ 1 ขึ้นไป');
  if (kind==='count') {
    if (!x.lot_no && n!==x.system_qty && countLots.some(l=>l.product_id===x.product.id && l.location_id===x.location.id && l.qty>0))
      return reject('กรุณาตรวจนับแยก Lot เมื่อยอดต่างกัน');
    x.counted_qty=n;
    x.difference=n-x.system_qty;
    renderCountLines();
    updateCountPreview();
  } else {
    if (kind==='issue') {
      const stock=issueInventory.find(s=>s.product.sku===x.sku&&s.location.code===x.location_code);
      const lots=issueLots.filter(l=>l.product_id===stock?.product_id && l.location_id===stock?.location_id);
      const available=x.lot_no?lots.find(l=>l.lot_no===x.lot_no)?.qty:stock?.qty-lots.reduce((v,l)=>v+l.qty,0);
      if (!(n<=available)) return reject('จำนวนเกินยอดคงเหลือ');
    }
    x.qty=n;
  }
  showPreview();
}
function previewRows(kind) {
  if (kind==='receive') return linesOf(kind).flatMap(({fields:[sku,location_code,qty],unit})=>{
    const p=exactProduct(receiveProducts,sku);
    const factor=p?.receive_units?.find(u=>u.code===unit)?.factor||1;
    return p && location_code && Number.isSafeInteger(Number(qty)) && Number.isSafeInteger(qty*factor) && Number(qty)>0 ? [{sku:p.sku,location_code,qty:Number(qty)*factor,unit:p.unit}] : [];
  });
  const rows=linesOf(kind).filter(x=>x!==editingLine);
  if (kind==='count') {
    const selection=countSelection();
    if (selection && $('cQty').value && Number.isSafeInteger($('cQty').valueAsNumber) && $('cQty').valueAsNumber>=0) rows.push({...selection,counted_qty:$('cQty').valueAsNumber});
    return rows;
  }
  if (kind==='issue') {
    const item=selectedIssueItem();
    if (item && (issueDirty||!rows.length) && Number.isSafeInteger(Number($('iQty').value)) && Number($('iQty').value)>0)
      rows.push({sku:item.stock.product.sku,location_code:item.stock.location.code,qty:Number($('iQty').value),unit:item.stock.product.unit});
    return rows;
  }
  try {rows.push(kind==='transfer'?readTransferItem():readAdjustmentItem());} catch { /* Unfinished input. */ }
  return rows.map(x=>{
    const p=exactProduct(kind==='transfer'?stockProducts(transferInventory):adjustmentProducts,x.sku);
    return {...x,sku:p?.sku||x.sku,unit:p?.unit};
  });
}
function showPreview() {
  const d=currentDocument;
  if (!d || d.baseline===undefined) return;
  const {kind,stock}=d, target=$(kind+'Preview');
  const rows=previewRows(kind);
  target.hidden=!rows.length;
  if (!rows.length) return;
  const summary=documentTotals(rows);
  target.innerHTML='<strong>'+esc(summary)+'</strong>';
  if (kind==='count') return;
  if (!stock) {
    target.append(stock===null?' · ไม่สามารถอ่านยอดคงเหลือได้':' · กำลังโหลดยอดคงเหลือ');
    return;
  }
  const balances=new Map();
  function add(x,location,delta) {
    const key=JSON.stringify([x.sku,location]);
    if (!balances.has(key)) {
      const inv=stock.find(s=>s.product?.sku===x.sku && s.location?.code===location);
      balances.set(key,{sku:x.sku,location,before:Number(inv?.qty||0),delta:0,unit:x.unit});
    }
    balances.get(key).delta+=delta;
  }
  for(const x of rows) {
    if (kind==='transfer') {
      add(x,x.from_location,-x.qty);
      add(x,x.to_location,x.qty);
    } else add(x,x.location_code,kind==='issue'||x.direction==='OUT'?-x.qty:x.qty);
  }
  target.insertAdjacentHTML('beforeend','<small>ยอดรวมทุก Lot ณ ตอนเปิดฟอร์ม · ประมาณการ'+(kind==='adjustment'?'หลังอนุมัติ':'หลังบันทึก')+'</small>'+
    table(['SKU','จุดเก็บ','ก่อน','เปลี่ยนแปลง','หลัง','หน่วย'],[...balances.values()].map(x=>
    `<tr><td>${esc(x.sku)}</td><td>${esc(x.location)}</td><td>${countNumber(x.before)}</td><td>${countNumber(x.delta)}</td><td class="${x.before+x.delta<0?'count-short':''}">${countNumber(x.before+x.delta)}</td><td>${esc(x.unit)}</td></tr>`)));
}
for (const kind of Object.keys(forms)) {
  const form=$(kind+'Form'), history=$(kind+'History');
  const detail=$(kind+'Detail');
  let returnPosition;
  history.addEventListener('click',event=>{
    if (event.target.closest('tbody button')) {
      returnPosition=[window.scrollX,window.scrollY];
      queueMicrotask(()=>{if(!detail.classList.contains('hidden')) detail.scrollIntoView({block:'start'});});
    }
  },true);
  detail.querySelector('button').addEventListener('click',()=>{
    if(returnPosition) requestAnimationFrame(()=>window.scrollTo(...returnPosition));
  });
  const open=history.querySelector('button[data-create]');
  open.onclick=()=>beginDocument(kind);
  open.insertAdjacentHTML('beforebegin','<button type="button" class="ghost">เปิดร่าง</button>');
  open.previousElementSibling.onclick=()=>chooseDraft(kind);
  const submit=$(kind+'Submit');
  submit.insertAdjacentHTML('beforebegin','<button type="button" class="ghost">บันทึกร่าง</button>');
  draftButtons[kind]={open:open.previousElementSibling,save:submit.previousElementSibling};
  submit.previousElementSibling.onclick=()=>saveDraft();
  const preview=document.createElement('div');
  preview.id=kind+'Preview';
  preview.className='document-facts';
  preview.hidden=true;
  const actions=submit.closest('.receive-footer')||submit.previousElementSibling;
  actions.before(preview);
  for(const type of ['input','change','click']) form.addEventListener(type,e=>{
    if(!preview.contains(e.target)) queueMicrotask(showPreview);
  });
}
window.addEventListener('beforeunload',event=>{
  if(changedForm()){event.preventDefault();event.returnValue='';}
});
document.addEventListener('click',event=>{
  const d=currentDocument;
  if(!d) return;
  const btn=event.target.closest('button');
  if(btn && (d.saving || d.restoreFailed) && (btn.id===d.kind+'Submit' || btn===draftButtons[d.kind].save)){
    event.preventDefault();
    event.stopImmediatePropagation();
    documentNotice(d.saving?'กำลังบันทึกร่าง':'โหลดข้อมูลไม่ครบ กรุณากลับไปเปิดใหม่',true);
    return;
  }
  if(editingLine && btn?.id===d.kind+'Submit') {
    event.stopImmediatePropagation();
    documentNotice('กรุณาบันทึกหรือยกเลิกการแก้ไขรายการก่อน',true);
    return;
  }
  if(!btn || (!btn.matches('.nav') && !/^(logout|show\w+History)\(/.test(btn.getAttribute('onclick')||''))) return;
  if (issueSaving||countSaving||$(d.kind+'Form').inert||$('receiveFields').inert||$('transferFields').inert
    || (changedForm() && !confirm('มีข้อมูลที่ยังไม่ได้บันทึก ต้องการออกจากหน้านี้หรือไม่?'))) {
    event.preventDefault();
    event.stopImmediatePropagation();
    return;
  }
  endEdit(d.kind);
  currentDocument=null;
},true);
