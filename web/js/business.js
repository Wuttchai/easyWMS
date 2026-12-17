const menuLabels = {
  dashboard:'ภาพรวม',reports:'รายงานผู้บริหาร',master:'ข้อมูลหลัก',inventory:'สต็อก',
  lots:'Lot / วันหมดอายุ',receive:'รับสินค้า',issue:'เบิกสินค้า',transfer:'ย้ายสินค้า',
  stockcount:'ตรวจนับ',adjustment:'ปรับยอด',movements:'ประวัติการเคลื่อนไหว'
};
function hasMenu(key) { return !!me && (me.role === 'ADMIN' || me.menus?.includes(key)); }

function menuSettings(form,row) {
  const role = form.querySelector('[name=role],#mf_role');
  const menu = document.createElement('fieldset');
  menu.className = 'menu-access';
  const save=form.querySelector('[type=submit]');
  if(save) save.before(menu);
  else form.append(menu);
  role.onchange = () => {
    const selected = row.role === role.value && row.menus ? row.menus :
      Object.keys(menuLabels).filter(k=>k!=='reports' || role.value!=='WAREHOUSE');
    menu.innerHTML = '<legend>เมนูที่อนุญาต</legend>' + (role.value==='ADMIN' ? 'ผู้ดูแลเข้าถึงทุกเมนู' :
      Object.entries(menuLabels).map(([key,title])=>`<label><input name="menus" type="checkbox" value="${key}" ${selected.includes(key)?'checked':''}> ${title}</label>`).join(''));
  };
  role.onchange();
}

function employeeMenus(){
  const field=document.createElement('select');
  field.id='mf_role';
  field.required=true;
  for(const name of ['WAREHOUSE','SUPERVISOR','ADMIN'])field.add(new Option(name,name));
  $('mf_role').replaceWith(field);
  menuSettings($('masterFields'),{});
  $('masterFields').insertAdjacentHTML('beforeend','<label>คลังที่แก้ไขสต็อกได้ · คั่นรหัสด้วย , (ว่าง = ทุกคลัง)<input id="newWarehouseScope"></label>');
}

async function showAuditChanges(entry) {
  const d = toolDialog('ก่อนและหลังแก้ไข · '+entry.actor+' · '+dateFmt(entry.created_at),
    '<div class="results"></div><button class="ghost">แสดงเพิ่ม</button>',true);
  const more = d.querySelector('.tool-content button');
  let offset=0;
  more.onclick = async () => {
    more.disabled=true;
    try {
      const changes = await api('/api/audit/'+entry.id+'/changes?offset='+offset) || [];
      const dest = d.querySelector('.results');
      if (!changes.length && !offset) dest.textContent='ไม่มีข้อมูลเปรียบเทียบสำหรับรายการนี้';
      for(const change of changes) {
        const a=JSON.parse(change.before||'{}'), b=JSON.parse(change.after||'{}');
        const keys=[...new Set([...Object.keys(a),...Object.keys(b)])];
        const rows=keys.filter(k=>JSON.stringify(a[k])!==JSON.stringify(b[k])).map(k=>[k,a[k],b[k]]);
        const ident=b.sku||a.sku||b.code||a.code||b.id||a.id||b.product_id||a.product_id;
        dest.insertAdjacentHTML('beforeend',`<h4>${esc(change.resource)} · ${esc(change.operation)} · ${esc(ident)}</h4>`+
          plainTable(['ฟิลด์','ก่อน','หลัง'],rows));
      }
      offset+=changes.length;
      more.hidden=changes.length<100;
    }catch(e){d.querySelector('[role=status]').textContent=e.message;}
    finally{more.disabled=false;}
  };
  await more.onclick();
}

let overview=null, overviewRequest=0, exportRows=[];
function activityStatus(days, slow, idle) {
  if(days==null || days<0)return 'ไม่มีประวัติ';
  if(days>=idle)return 'ไม่เคลื่อนไหว';
  return days>=slow?'เคลื่อนไหวช้า':'ปกติ';
}

async function loadOverview() {
  if(!hasMenu('reports'))return;
  const request=++overviewRequest;
  overview=null;
  $('reportRows').replaceChildren();
  $('reportMetrics').replaceChildren();
  $('reportNote').textContent='กำลังคำนวณยอดคงเหลือ...';
  $('exportReport').disabled=true;
  try{
    const data=await api('/api/reports/overview');
    if(request!==overviewRequest || !hasMenu('reports'))return;
    overview=data;
    $('reportAsOf').textContent='ข้อมูล ณ '+data.as_of+' · รวมทุกคลัง · เวลาไทย';
    $('reportFilters').oninput=renderOverview;
    renderOverview();
  }catch(e){$('reportNote').textContent=e.message;}
}

function renderOverview(){
  if(!overview)return;
  const slow=Number($('slowDays').value),idle=Number($('idleDays').value);
  $('exportReport').disabled=true;
  $('reportRows').replaceChildren();
  $('reportMetrics').replaceChildren();
  if(!Number.isSafeInteger(slow)||!Number.isSafeInteger(idle)||slow<1||idle<=slow){
    $('reportNote').textContent='ระบุจำนวนวันเป็นจำนวนเต็มบวก โดยเกณฑ์ไม่เคลื่อนไหวต้องมากกว่าเกณฑ์เคลื่อนไหวช้า';
    return;
  }
  const rows=overview.rows||[];
  const products=[...new Map(rows.map(r=>[r.sku,r])).values()];
  const status=r=>activityStatus(r.idle,slow,idle);
  const m=overview.metrics;
  const tiles=[['ใบรับ · 30 วัน',m.receipts],['ใบเบิก · 30 วัน',m.issues],['รออนุมัติ · เอกสาร',m.pending_docs],['รออนุมัติ · รายการ',m.pending],
    ['ถึงขั้นต่ำ · SKU',m.low],['หมดอายุ / ภายใน 30 วัน · จุดเก็บ',m.expiring],
    ['เคลื่อนไหวช้า · SKU',products.filter(p=>status(p)==='เคลื่อนไหวช้า').length,'slow'],
    ['ไม่เคลื่อนไหว · SKU',products.filter(p=>status(p)==='ไม่เคลื่อนไหว').length,'idle']];
  const distribution=['ปกติ','เคลื่อนไหวช้า','ไม่เคลื่อนไหว','ไม่มีประวัติ'].map((label,i)=>({
    label,n:products.filter(p=>status(p)===label).length,color:['#16796d','#c47700','#b7374e','#687a93'][i]
  }));
  $('reportMetrics').innerHTML=tiles.map(([title,n,key])=>
    `<div><small>${title}</small><b>${fmt(n)}</b>${key?`<button class="ghost" onclick="$('reportKind').value='${key}';$('reportTerm').value='';renderOverview()">ดูรายการ</button>`:''}</div>`).join('');
  if(products.length) $('reportMetrics').insertAdjacentHTML('beforeend',`<section class="stock-share">
    <strong>สัดส่วนสินค้าในคลัง · ${fmt(products.length)} SKU</strong>
    <div aria-hidden="true">${distribution.map(x=>`<i style="flex:${x.n};background:${x.color}"></i>`).join('')}</div>
    ${distribution.map(x=>`<span style="border-color:${x.color}">${x.label} ${fmt(x.n)} (${fmt(100*x.n/products.length)}%)</span>`).join('')}
    </section>`);
  const kind=$('reportKind').value;
  const aging=kind==='aging';
  const term=$('reportTerm').value.toLocaleLowerCase().trim();
  const matched=new Set(rows.filter(r=>[r.sku,r.name,r.lot_no].some(v=>v?.toLocaleLowerCase().includes(term))).map(r=>r.sku));
  const headers=['SKU','สินค้า','หน่วย',...(aging?['Lot','คงเหลือ','0–30 วัน','31–60 วัน','61–90 วัน','เกิน 90 วัน','ไม่ทราบอายุ']:
    ['คงเหลือ','เบิกล่าสุด','วันไม่เบิก','แถวเบิก 30 วัน','กลุ่ม'])];
  const values=(aging?rows:products).filter(r=>matched.has(r.sku) &&
    (!aging || [r.sku,r.name,r.lot_no].some(v=>v?.toLocaleLowerCase().includes(term))) &&
    (aging||kind==='all'||status(r)===(kind==='slow'?'เคลื่อนไหวช้า':'ไม่เคลื่อนไหว')))
    .map(r=>[r.sku,r.name,r.unit,...(aging?[r.lot_no||'-',r.qty,r.d30,r.d60,r.d90,r.older,r.unknown]:
      [r.total,r.issued||'ยังไม่พบการเบิก',r.idle??'-',r.issues,status(r)])]);
  $('reportNote').textContent=values.length+' รายการ · '+(aging?
    'อายุประมาณการแบบ FIFO แยกตาม SKU และ Lot รวมทุก Location ไม่เริ่มนับใหม่เมื่อย้าย ยอดยกมาและยอดปรับเข้าจัดเป็นไม่ทราบอายุ':
    'นับวันจากการเบิกล่าสุด หากยังไม่เคยเบิกใช้วันรับหรือปรับเข้าครั้งแรก เฉพาะสินค้าที่มียอดคงเหลือ ไม่นับใบที่กลับรายการแล้ว');
  exportRows=[headers,...values];
  $('exportReport').disabled=!values.length;
  renderSearchTable('reportRows',plainTable(headers,values.map(row=>row.map(v=>typeof v==='number'?countNumber(v):v))),
    {key:kind,pageSize:15,page:1,onFiltered:indices=>{
      exportRows=[headers,...indices.map(i=>values[i])];
      $('exportReport').disabled=!indices.length;
    }});
}

function exportOverview(){
  if(!hasMenu('reports')||!overview||$('exportReport').disabled)return;
  const cell=value=>{
    let text=String(value??'');
    if(typeof value==='string' && /^[\s]*[=+@-]/.test(text))text="'"+text;
    return '"'+text.replaceAll('"','""')+'"';
  };
  const blob=new Blob(['\ufeff'+exportRows.map(row=>row.map(cell).join(',')).join('\r\n')],{type:'text/csv;charset=utf-8'});
  const link=document.createElement('a');
  link.href=URL.createObjectURL(blob);
  link.download='EasyWMS-'+$('reportKind').value+'-'+overview.as_of+'.csv';
  link.click();
  setTimeout(()=>URL.revokeObjectURL(link.href),1000);
}
