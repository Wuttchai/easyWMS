// Shared history controls search the full database, independent of the visible page.
const historyControls = new Map();
async function historyData(id, path) {
  const limit = id === 'movementsTable' ? 300 : 100;
  let state = historyControls.get(id);
  if (!state) {
    const controls = document.createElement('form');
    controls.className = 'history-search';
    controls.innerHTML = '<input type="search" aria-label="ค้นหาทุกช่วงเวลา" placeholder="ค้นหาทุกช่วงเวลา · เอกสาร สินค้า Location หรือ Lot"><button>ค้นหา</button><button type="reset" class="ghost">ล้าง</button><button type="button" class="ghost" disabled>ใหม่กว่า</button><small></small><button type="button" class="ghost" disabled>เก่ากว่า</button>';
    $(id).before(controls);
    const reload = {stockCountTable: loadStockCounts, adjustmentTable: loadAdjustments, transferTable: loadTransferHistory,
      issueTable: loadIssueHistory, receiveTable: loadReceiveHistory, movementsTable:loadMovements}[id];
    const [field,,,prev,next] = controls.elements;
    field.insertAdjacentHTML('afterend','<label>ตั้งแต่<input type="date"></label><label>ถึง<input type="date"></label>');
    const [from,to] = controls.querySelectorAll('[type=date]');
    from.onchange = () => to.min = from.value;
    controls.insertAdjacentHTML('beforeend','<button type="button" class="ghost">ส่งออก Excel</button>');
    const download = controls.lastElementChild;
    download.title = 'ส่งออกทุกชุดตามคำค้นและช่วงวันที่ที่ค้นหาแล้ว';
    download.onclick = async () => {
      download.disabled=true;
      try {
        const blob = await api(path+(path.includes('?')?'&':'?')+new URLSearchParams({...state.filter, export:'xlsx'}));
        const link=document.createElement('a');
        link.href=URL.createObjectURL(blob);
        link.download=id.replace('Table','')+'-'+new Date().toISOString().slice(0,10)+'.xlsx';
        link.click();
        setTimeout(()=>URL.revokeObjectURL(link.href),30000);
      } catch(e) {documentNotice(e.message,true);}
      finally {download.disabled=false;}
    };
    state = {offset:0, filter:{}, prev, next, label:controls.querySelector('small'), sequence:0};
    historyControls.set(id,state);
    function run(offset) {
      state.offset = offset;
      sessionStorage.setItem('history:'+me.id+':'+id,JSON.stringify(state.filter));
      tableSearchStates.delete(id + ':');
      reload();
    }
    controls.onsubmit = event => {event.preventDefault(); state.filter={q:field.value.trim(),from:from.value,to:to.value}; run(0);};
    controls.onreset = () => {state.filter={};to.min='';run(0);};
    prev.onclick = () => run(Math.max(0,state.offset-limit));
    next.onclick = () => run(state.offset+limit);
  }
  if(state.owner!==me.id){
    state.owner=me.id;
    state.offset=0;
    try{state.filter=JSON.parse(sessionStorage.getItem('history:'+me.id+':'+id)||'{}')||{};}catch{state.filter={};}
    const [search,start,end]=state.prev.form.querySelectorAll('input');
    search.value=state.filter.q||'';
    start.value=state.filter.from||'';
    end.min=start.value;
    end.value=state.filter.to||'';
  }
  const sequence = ++state.sequence;
  state.prev.disabled = state.next.disabled = true;
  const url = path + (path.includes('?') ? '&' : '?') + new URLSearchParams({offset:state.offset,limit:limit+1,...state.filter});
  try {
    const rows = await api(url) || [];
    if (state.sequence === sequence) {
      const key = x => id==='movementsTable' ? x.id : x.history_key || x.document_no || x.document_id || x.receipt_id || x.id;
      const keys = [...new Set(rows.map(key))];
      const visible=new Set(keys.slice(0,limit));
      state.next.disabled = keys.length <= limit;
      state.label.textContent = 'ชุดที่ ' + (state.offset / limit + 1);
      return rows.filter(x=>visible.has(key(x)));
    }
    return rows;
  } finally {
    if (state.sequence === sequence) state.prev.disabled = !state.offset;
  }
}

function toolDialog(title, content, wide = false) {
  const dialog = document.createElement('dialog');
  dialog.className = 'unit-editor tool-dialog' + (wide ? ' tool-wide' : '');
  dialog.innerHTML = `<div class="receive-toolbar"><h3>${esc(title)}</h3><button type="button" class="ghost">ปิด</button></div>
    <div class="tool-content">${content}</div><div class="msg error" role="status"></div>`;
  dialog.querySelector('button').onclick = () => dialog.close();
  dialog.onclose = () => dialog.remove();
  document.body.append(dialog);
  dialog.showModal();
  return dialog;
}

function submitTool(dialog, action) {
  const form = dialog.querySelector('form');
  form.onsubmit = async event => {
    event.preventDefault();
    const button = form.querySelector('[type=submit]');
    if (button.disabled) return;
    button.disabled = true;
    try { await action(new FormData(form)); dialog.close(); }
    catch (e) { dialog.querySelector('[role=status]').textContent = e.message; }
    finally { button.disabled = false; }
  };
}

function openTools() {
  const options = [['Stock Card รายสินค้า', stockCard], ['สินค้าต่ำกว่าจุดสั่งซื้อ', () => stockAlerts(false)],
    ['สินค้าใกล้หมดอายุและหมดอายุ', () => stockAlerts(true)], ['เปลี่ยนรหัสผ่าน', () => passwordDialog()]];
  if (me.role === 'ADMIN') options.push(['ตั้งค่าบริษัทและเลขเอกสาร', companyDialog],['ประวัติการทำรายการ',auditDialog]);
  if(Object.values(orderKinds).some(([,menu])=>hasMenu(menu)))options.push(['ใบงาน PO / SO · คืนสินค้า · QC',orderHome]);
  if(hasMenu('movements'))options.push(['ค้นหาสินค้าและเอกสารของฉัน',workspaceSearch]);
  if(hasMenu('reports'))options.push(['กราฟรับเบิกและมูลค่าสต็อก',showInsights]);
  if(me.role==='ADMIN')options.push(['กำหนดต้นทุนมาตรฐาน',costEditor]);
  if(me.role==='ADMIN')options.push(['สถานะระบบ · สำรองข้อมูล · License',systemInfo]);
  if(hasMenu('master'))options.push(['ส่งออกสินค้า Excel / แม่แบบนำเข้า',async()=>{
    const link=document.createElement('a');
    link.href=URL.createObjectURL(await api('/api/products/export?format=xlsx'));
    link.download='products.xlsx';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1500);
  }]);
  const dialog = toolDialog('เครื่องมือ · EasyWMS', '<div class="tool-menu"></div>');
  for (const [index,[label,run]] of options.entries()) {
    if(index<3 && !hasMenu(['movements','inventory','lots'][index])) continue;
    const button = document.createElement('button');
    button.className = 'ghost';
    button.textContent = label;
    button.onclick = async () => {try {await run();dialog.close();} catch(e){dialog.querySelector('[role=status]').textContent=e.message;}};
    dialog.querySelector('.tool-menu').append(button);
  }
}

function passwordDialog(account = me) {
  const own = account.id === me.id;
  const dialog = toolDialog((own?'เปลี่ยนรหัสผ่าน':'ตั้งรหัสผ่านใหม่') + ' · ' + account.username,
    `<form>${own ? '<label>รหัสผ่านปัจจุบัน<input type="password" name="current" required autocomplete="current-password"></label>' : ''}
    <label>รหัสผ่านใหม่ (12–72 ไบต์)<input name="password" type="password" required autocomplete="new-password"></label>
    <label>ยืนยันรหัสผ่าน<input name="again" type="password" required autocomplete="new-password"></label>
    <p>เมื่อบันทึกแล้ว บัญชีนี้ต้องเข้าสู่ระบบใหม่ทุกอุปกรณ์</p><button type="submit">บันทึก</button></form>`);
  submitTool(dialog, async data => {
    if (data.get('password') !== data.get('again')) throw Error('รหัสผ่านไม่ตรงกัน');
    await api(own ? '/api/password' : '/api/employees/' + encodeURIComponent(account.id) + '/password',
      {method:'PUT',body:JSON.stringify({current:data.get('current'),password:data.get('password')})});
    if (own) logout();
  });
}

function editMasterRecord(row) {
  if (activeMaster === 'products') return editProduct(row);
  const def = masterDefs[activeMaster];
  const fields = def.fields.filter(([k])=>['name','phone','email','address'].includes(k)).map(([k,label])=>
    `<label>${esc(label)}<input name="${k}" value="${esc(row[k])}" ${k==='name'?'required':''}></label>`).join('');
  const account = activeMaster === 'employees';
  const access = account ? `<label>สิทธิ์<select name="role">${['ADMIN','SUPERVISOR','WAREHOUSE'].map(role=>`<option ${row.role===role?'selected':''}>${role}</option>`).join('')}</select></label>
    <label><input type="checkbox" name="active" ${row.active?'checked':''}> เปิดใช้งาน</label>` : '';
  const dialog = toolDialog('แก้ไข '+row.code, '<form>'+fields+access+'<button type="submit">บันทึก</button></form>');
  if (account) {
    const form=dialog.querySelector('form');
    menuSettings(form,row);
    form.querySelector('button[type=submit]').insertAdjacentHTML('beforebegin',
      '<label>คลังที่แก้ไขสต็อกได้ · คั่นรหัสด้วย , (ว่าง = ทุกคลัง ยังดูข้อมูลได้ทุกคลัง)<input name="scope" value="'+esc((row.write_warehouses||[]).join(', '))+'"></label>');
  }
  submitTool(dialog, async data => {
    const body = Object.fromEntries(data);
    if (account) {
      body.active=data.has('active');
      body.write_warehouses=String(data.get('scope')||'').split(',').map(s=>s.trim()).filter(Boolean);
      if (body.role !== 'ADMIN') body.menus=data.getAll('menus');
    }
    await api('/api/master/'+def.url+'/'+encodeURIComponent(row.id),{method:'PUT',body:JSON.stringify(body)});
    await loadMaster(masterPage);
  });
}

function editProduct(product) {
  const fields = masterDefs.products.fields.map(([key,label,type]) =>
    `<label>${esc(label)}<input name="${key}" value="${esc(product[key])}" type="${type || 'text'}"
      ${key==='sku'?'readonly':''} ${['name','unit'].includes(key)?'required':''} ${type==='number'?'min="0" step="1" inputmode="numeric" required':''}></label>`).join('');
  const d = toolDialog('แก้ไขสินค้า', '<form>'+fields+'<button type="submit">บันทึก</button></form>');
  d.querySelector('form button').insertAdjacentHTML('beforebegin','<label><input name="serial_tracked" type="checkbox" '+(product.serial_tracked?'checked':'')+'> ติดตาม Serial ในช่อง Lot · 1 ชิ้นต่อหมายเลข</label>');
  submitTool(d, async data => {
    const body = Object.fromEntries(data);
    body.min_stock = Number(body.min_stock);
    body.max_stock = Number(body.max_stock);
    body.serial_tracked = data.has('serial_tracked');
    await api('/api/products/'+encodeURIComponent(product.id),{method:'PUT',body:JSON.stringify(body)});
    await loadMaster(masterPage);
  });
}

async function companyDialog() {
  const co = await api('/api/company');
  const dialog = toolDialog('ข้อมูลบริษัทและเลขเอกสาร', `<form>
    <label>ชื่อบริษัท<input name="name" required value="${esc(co.name)}"></label>
    <label>ที่อยู่<textarea name="address">${esc(co.address)}</textarea></label>
    <label>รหัสนำหน้าเอกสาร<input name="prefix" value="${esc(co.prefix)}" maxlength="12" pattern="[A-Za-z0-9_\\-]*"></label>
    <small>เมื่อเว้นเลขอ้างอิงว่าง ระบบจะใช้รหัสนำหน้า ประเภทเอกสาร วันที่ และลำดับรายวัน เช่น WH-RCV-20261216-00001</small>
    <label>โลโก้ PNG / JPEG สูงสุด 256 KB<input type="file" name="logo" accept="image/png,image/jpeg"></label>
    ${co.logo?'<label><input type="checkbox" name="remove"> นำโลโก้ออก</label>':''}
    <button type="submit">บันทึก</button></form>`);
  submitTool(dialog, async data => {
    let logo = data.has('remove') ? '' : co.logo;
    const file = data.get('logo');
    if (file.size > 256*1024) throw Error('รูปใหญ่เกิน 256 KB');
    if (file.size) logo = await new Promise((resolve,reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(Error('อ่านไฟล์ไม่ได้'));
      reader.readAsDataURL(file);
    });
    await api('/api/company',{method:'PUT',body:JSON.stringify({name:data.get('name'),address:data.get('address'),prefix:data.get('prefix').toUpperCase(),logo})});
  });
}

function plainTable(headers, rows) {
  return table(headers,rows.map(values => '<tr>'+values.map(v=>'<td>'+esc(v ?? '-')+'</td>').join('')+'</tr>'));
}

async function auditDialog() {
  const dialog = toolDialog('ประวัติการทำรายการ','<div class="results"></div><button class="ghost">โหลดเก่ากว่า</button>',true);
  const more = dialog.querySelector('.tool-content button');
  const rows = [];
  more.onclick = async () => {
    more.disabled = true;
    try {
      const page = await api('/api/audit?before=' + (rows.at(-1)?.id || '')) || [];
      rows.push(...page);
      dialog.querySelector('.results').innerHTML = plainTable(['วันที่','ผู้ใช้','รายการ','เส้นทาง','ข้อมูล'],rows.map(x =>
        [dateFmt(x.created_at),x.actor,x.action,x.target,x.details]));
      dialog.querySelectorAll('tbody tr').forEach((tr,i)=>{
        if (!rows[i]) return;
        const btn=document.createElement('button');
        btn.className='mini';
        btn.textContent='ก่อน / หลัง';
        btn.onclick=()=>showAuditChanges(rows[i]);
        const summary=document.createElement('details');
        const label=document.createElement('summary');
        label.textContent='ข้อมูลรายการ';
        summary.append(label,document.createTextNode(rows[i].details));
        tr.lastElementChild.replaceChildren(btn,summary);
      });
      more.hidden = page.length < 100;
    } catch(e) {dialog.querySelector('[role=status]').textContent=e.message;}
    finally {more.disabled=false;}
  };
  await more.onclick();
}

async function stockCard() {
  const products = await api('/api/products') || [];
  const dialog = toolDialog('Stock Card รายสินค้า',`<div class="history-search">
    <input type="search" placeholder="ชื่อสินค้า / SKU / Barcode" aria-label="ค้นหาสินค้า">
    <select aria-label="สินค้า"></select><button>แสดง</button></div>
    <div class="results"></div><button class="ghost" hidden>โหลดเก่ากว่า</button>`,true);
  const input = dialog.querySelector('input'), select = dialog.querySelector('select');
  const [run,more] = dialog.querySelectorAll('.tool-content button');
  let rows = [];
  input.oninput = () => {
    select.innerHTML = matchProducts(products,input.value).map(p=>`<option value="${esc(p.id)}">${esc(p.sku)} · ${esc(p.name)} (${esc(p.unit)})</option>`).join('');
    run.disabled = !select.value;
    select.onchange();
  };
  select.onchange = () => {rows=[];more.hidden=true;dialog.querySelector('.results').replaceChildren();};
  run.onclick = () => {select.onchange();more.onclick();};
  input.onkeydown = event => {if(event.key==='Enter') run.click();};
  more.onclick = async () => {
    const target = rows;
    more.disabled=true;
    try {
      const page = await api('/api/stock-card/'+encodeURIComponent(select.value)+'?offset='+rows.length) || [];
      if (rows !== target) return;
      rows.push(...page);
      dialog.querySelector('.results').innerHTML = plainTable(['วันที่','เอกสาร','ประเภท','Location','Lot','จำนวน','คงเหลือที่ Location','ผู้ทำรายการ'],
        rows.map(x=>[dateFmt(x.created_at),x.reference,x.type,x.code,x.lot_no||'-',countNumber(x.qty),countNumber(x.balance),x.created_by]));
      more.hidden=page.length<300;
    } catch(e){dialog.querySelector('[role=status]').textContent=e.message;}
    finally {more.disabled=false;}
  };
  input.oninput();
  input.focus();
}

async function stockAlerts(expiry) {
  if (expiry) {
    const lots = await api('/api/inventory-lots') || [];
    const today = new Date().toLocaleDateString('sv-SE',{timeZone:'Asia/Bangkok'});
    const end = new Date(Date.parse(today)+30*86400000).toISOString().slice(0,10);
    const rows = lots.filter(x=>x.qty>0 && x.exp_date && x.exp_date.slice(0,10)<=end)
      .sort((a,b)=>a.exp_date.localeCompare(b.exp_date));
    toolDialog('Lot หมดอายุหรือจะหมดอายุภายใน 30 วัน',plainTable(['SKU','สินค้า','Location','Lot','วันหมดอายุ','คงเหลือ','สถานะ'],
      rows.map(x=>[x.product.sku,x.product.name,x.location.code,x.lot_no,x.exp_date.slice(0,10),countNumber(x.qty),x.exp_date.slice(0,10)<today?'หมดอายุ':'ใกล้หมดอายุ'])),true);
  } else {
    const [products,inventory] = await Promise.all([api('/api/products'),api('/api/inventory')]);
    const balances = new Map();
    for (const row of inventory||[]) balances.set(row.product_id,(balances.get(row.product_id)||0)+Number(row.qty));
    const rows = (products||[]).filter(p=>(balances.get(p.id)||0)<=p.min_stock);
    toolDialog('ยอดถึงขั้นต่ำ · แนะนำเติมถึงยอดสูงสุดตามสต็อกจริง',plainTable(['SKU','สินค้า','คงเหลือ','ขั้นต่ำ','สูงสุด','แนะนำเติม','หน่วย'],
      rows.map(p=>[p.sku,p.name,countNumber(balances.get(p.id)||0),countNumber(p.min_stock),p.max_stock||'-',p.max_stock?countNumber(p.max_stock-(balances.get(p.id)||0)):'-',p.unit])),true);
  }
}

function renderMovementDocuments(id, rows, page, pageSize, onPage, title, reload) {
  const grouped = new Map();
  for(const row of rows) {
    const key=row.history_key || row.document_id || row.id;
    if(!grouped.has(key)) grouped.set(key,[]);
    grouped.get(key).push(row);
  }
  const docs = Array.from(grouped.values());
  const transfer = id==='transferTable';
  const markup = docs.map((lines,i)=>{
    const h=lines[0];
    const keywords=lines.flatMap(x=>[x.product?.sku,x.product?.name,x.location?.code,x.lot_no,x.note]).join(' ');
    const destination=transfer ? [...new Set(lines.map(x=>x.note?.replace(/^To /,'')||'-'))].join(', ') : h.customer_name || h.issue_purpose || '-';
    return `<tr><td data-search-date="${dateSearchValue(h.created_at)}">${dateFmt(h.created_at)}</td><td>${esc(h.reference||'-')}</td>
      <td>${esc(destination)}</td><td>${lines.length}<span hidden> ${esc(keywords)}</span></td>
      <td>${esc(h.created_by)}</td><td>${badge(h.reversed_by?'REVERSED':'SAVED')}</td>
      <td><button class="ghost" data-doc="${i}">ดูรายละเอียด</button></td></tr>`;
  });
  renderSearchTable(id,table(['วันที่','เอกสาร',transfer?'ปลายทาง':'ผู้รับ / ประเภท','รายการสินค้า','ผู้ทำรายการ','สถานะ','ดำเนินการ'],markup),{page,pageSize,onPage});
  $(id).onclick = event => {
    const button=event.target.closest('button[data-doc]');
    if(!button)return;
    const lines=docs[button.dataset.doc];
    const page = transfer ? 'transfer' : 'issue';
    const subtitle = $('pageSub').textContent;
    $(page+'DetailBody').innerHTML = documentBody(lines);
    documentActions(page+'DocActions', title, lines, reload);
    $(page+'History').classList.add('hidden');
    $(page+'Detail').classList.remove('hidden');
    $('pageSub').textContent = 'รายละเอียด' + title;
    const back = $(page+'DetailBack');
    back.onclick = () => {
      $(page+'Detail').classList.add('hidden');
      $(page+'History').classList.remove('hidden');
      $('pageSub').textContent = subtitle;
      button.focus();
    };
    back.focus();
  };
}

function documentBody(lines) {
  const h=lines[0];
  const adjustment=!!h.direction, count=!!h.document_no&&!adjustment,transfer=h.type==='TRANSFER_OUT',receipt=h.type==='IN';
  const meta=[['เอกสาร',h.document_no||h.reference||'-'],['วันที่',dateFmt(h.created_at)],['ผู้ทำรายการ',h.created_by||h.requested_by],
    ['เหตุผล',h.reason_code],['ผู้ขาย',h.supplier_name||h.supplier_code],['ลูกค้า',h.customer_name||h.customer_code],
    ['ประเภท',h.issue_purpose],['หมายเหตุ',transfer?'':h.note],['กลับรายการแล้ว',h.reversed_by]];
  const header=meta.filter(([,v])=>v).map(([k,v])=>`<div><small>${k}</small> ${esc(v)}</div>`).join('');
  const extra=adjustment?['ประเภท','จำนวน','สถานะ']:count?['ยอดระบบ','นับจริง','ผลต่าง','สถานะ']:receipt?['รับจริง','เข้าสต็อก','ผลิต','หมดอายุ']:transfer?['ปลายทาง','จำนวน']:['จำนวน'];
  const body=lines.map((x,i)=>{
    const unit=x.unit||x.base_unit||x.product?.unit||'';
    const qty=countNumber(x.qty)+' '+unit;
    const values=adjustment?[statusText(x.direction),qty,statusText(x.status)]:count?[countNumber(x.system_qty),countNumber(x.counted_qty),countNumber(x.difference),statusText(x.status)]:
      receipt?[countNumber(x.receive_qty??x.qty)+' '+(x.receive_unit||unit),qty,dFmt(x.mfg_date),dFmt(x.exp_date)]:
      transfer?[x.note?.replace(/^To /,''),qty]:[qty];
    return [i+1,x.product?.sku,x.product?.name,x.location?.code,x.lot_no||'-',unit,...values];
  });
  return '<div class="receive-metadata">'+header+'</div>'+plainTable(['#','SKU','สินค้า','Location','Lot','หน่วยหลัก',...extra],body);
}

function documentActions(target,title,lines,reload) {
  const el=typeof target==='string'?$(target):target, h=lines[0];
  el.replaceChildren();
  const print=document.createElement('button');
  print.textContent='พิมพ์ / บันทึก PDF';
  print.onclick=()=>printDocument(title,lines);
  el.append(print);
  const facts=el.nextElementSibling?.matches('.document-facts') ? el.nextElementSibling : null;
  if(facts) facts.remove();
  el.insertAdjacentHTML('afterend',documentFacts(lines));
  if(h.reversed_by) el.append('กลับรายการแล้ว · '+h.reversed_by);
  else if(h.document_id && reload && ['ADMIN','SUPERVISOR'].includes(me?.role)) {
    const reverse=document.createElement('button');
    reverse.className='ghost danger';
    reverse.textContent='กลับรายการทั้งใบ';
    reverse.onclick=async()=>{
      const reason=prompt('ระบุเหตุผลที่ต้องการกลับรายการ '+h.reference)?.trim();
      if(!reason || !confirm('ยืนยันกลับรายการทั้งเอกสาร '+h.reference+' และปรับสต็อกทันที?'))return;
      reverse.disabled=true;
      try{
        const result=await api('/api/documents/'+encodeURIComponent(h.document_id)+'/reverse',{method:'POST',body:JSON.stringify({reason})});
        documentNotice('กลับรายการแล้ว '+result.reference);
        loadDashboard();
        reload();
      }catch(e){documentNotice(e.message,true);reverse.disabled=false;}
    };
    el.append(reverse);
  }
}

async function printDocument(title,lines) {
  const w=window.open('','_blank');
  if(!w)return documentNotice('กรุณาอนุญาตให้เปิดหน้าต่างพิมพ์',true);
  try {
    const co=await api('/api/company');
    w.document.write(`<!doctype html><html lang="th"><head><meta charset="utf-8"><title>${esc(title)} · ${esc(lines[0].document_no||lines[0].reference)}</title>
    <style>@page{size:A4 landscape;margin:12mm}body{font:14px Tahoma,sans-serif;color:#18314a}img{max-width:160px;max-height:60px;float:right}
    .receive-metadata{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin:20px 0}small{color:#556679}
    table{width:100%;border-collapse:collapse;font-size:12px}td,th{border:1px solid #abc;padding:7px;overflow-wrap:anywhere}tr{break-inside:avoid}
    footer{margin:60px 0;text-align:center;break-inside:avoid}</style></head><body>
    ${co.logo?'<img alt="logo" src="'+esc(co.logo)+'">':''}<h2>${esc(co.name)}</h2><p>${esc(co.address)}</p><h1>${esc(title)}</h1>
    ${documentBody(lines)}${documentFacts(lines)}<footer>ผู้จัดทำ __________________________ &nbsp; &nbsp; ผู้ตรวจสอบ __________________________</footer></body></html>`);
    w.document.close();
    await Promise.all(Array.from(w.document.images,img=>img.decode()));
    w.print();
  }catch(e){w.close();documentNotice(e.message,true);}
}
