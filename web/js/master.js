const masterDefs={
 products:{title:'Product Master',sub:'สินค้าและหน่วยรับสินค้า',url:'products',fields:[['sku','SKU'],['name','Product Name'],['barcode','Barcode'],['unit','Unit'],['category_code','Category'],['storage_type','Storage Type'],['min_stock','Min Stock','number'],['max_stock','Max Stock (0 = off)','number']],headers:['SKU','Name','Barcode','หน่วยหลัก','หน่วยรับ','Category','Storage','Min','Max','Label','Action'],row:x=>[x.sku,x.name,x.barcode||'-',x.unit,{action:'units',product:x},x.category_code||'-',x.storage_type||'-',fmt(x.min_stock),x.max_stock||'-',{action:'print',sku:x.sku},masterDeleteButton(x)]},
 warehouses:{title:'Warehouse Master',sub:'คลังสินค้า',url:'warehouses',fields:[['code','Code'],['name','Name'],['address','Address']],headers:['Code','Name','Address','Action'],row:x=>[x.code,x.name,x.address||'-',masterDeleteButton(x)]},
 zones:{title:'Zone Master',sub:'พื้นที่ภายในคลัง',url:'zones',fields:[['warehouse_code','Warehouse','select','warehouses'],['code','Code'],['name','Name']],headers:['Warehouse','Code','Name','Action'],row:x=>[x.warehouse_code,x.code,x.name,masterDeleteButton(x)]},
 locations:{title:'Location Master',sub:'Rack / Bay / Bin',url:'locations',fields:[['warehouse_code','Warehouse','select','warehouses'],['zone_code','Zone','select','zones'],['code','Code'],['name','Name']],headers:['Warehouse','Zone','Code','Name','Action'],row:x=>[x.warehouse_code,x.zone_code,x.code,x.name||'-',masterDeleteButton(x)]},
 units:{title:'Unit Master',sub:'หน่วยนับ',url:'units',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 categories:{title:'Category Master',sub:'หมวดสินค้า',url:'categories',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 storageTypes:{title:'Storage Type',sub:'ประเภทการจัดเก็บ',url:'storage-types',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 reasonCodes:{title:'Reason Code',sub:'เหตุผล Movement / Adjustment',url:'reason-codes',fields:[['code','Code'],['name','Name'],['movement_type','Movement Type']],headers:['Code','Name','Type','Action'],row:x=>[x.code,x.name,x.movement_type,masterDeleteButton(x)]},
 employees:{title:'User / Employee',sub:'User + Role Permission',url:'employees',fields:[['code','Code'],['name','Name'],['username','Username'],['password','Password','password'],['role','Role'],['email','Email']],headers:['Code','Name','Username','Role','Email','Active','Action'],row:x=>[x.code,x.name,x.username,x.role,x.email||'-',x.active?'Yes':'No',masterDeleteButton(x)]},
 suppliers:{title:'Supplier Master',sub:'ผู้ขาย',url:'suppliers',fields:[['code','Code'],['name','Name'],['phone','Phone'],['email','Email']],headers:['Code','Name','Phone','Email','Action'],row:x=>[x.code,x.name,x.phone||'-',x.email||'-',masterDeleteButton(x)]},
 customers:{title:'Customer Master',sub:'ลูกค้า',url:'customers',fields:[['code','Code'],['name','Name'],['phone','Phone'],['email','Email']],headers:['Code','Name','Phone','Email','Action'],row:x=>[x.code,x.name,x.phone||'-',x.email||'-',masterDeleteButton(x)]}
};

document.querySelectorAll('.master-card').forEach(b=>b.onclick=()=>{document.querySelectorAll('.master-card').forEach(x=>x.classList.remove('active'));b.classList.add('active');activeMaster=b.dataset.master;loadMaster()});
const masterPageSize = 5;
let masterPage = 1, masterRows = [], masterLoadId = 0;

async function loadMaster(page = 1) {
  const loadId = ++masterLoadId;
  const d = masterDefs[activeMaster];
  masterRows = [];
  masterPage = page;
  $('masterTitle').textContent = d.title;
  $('masterSub').textContent = d.sub;
  $('exportProductBtn').style.display = activeMaster === 'products' ? '' : 'none';
  $('importProductBtn').style.display = activeMaster === 'products' ? '' : 'none';
  $('masterTable').textContent = 'กำลังโหลดรายการ...';
  try {
    const rows = await api('/api/' + d.url);
    if (loadId !== masterLoadId) return;
    masterRows = rows || [];
    renderMasterPage();
  } catch (e) {
    if (loadId !== masterLoadId) return;
    $('masterTable').innerHTML = `<div class="empty">${esc(e.message)}</div>`;
  }
}

function renderMasterPage() {
  const d = masterDefs[activeMaster];
  renderSearchTable('masterTable', table(d.headers, masterRows.map(x => `<tr>${d.row(x).map(v => `<td>${masterCell(v)}</td>`).join('')}</tr>`)), {key: activeMaster, page: masterPage, pageSize: masterPageSize, onPage: page => { masterPage = page; }});
}

// Only locally constructed action descriptors can create buttons. All database
// text is escaped, and values never enter inline JavaScript handlers.
function masterCell(value) {
  if (value?.action === 'units') {
    const product = value.product;
    const codes = (product.receive_units || []).map(u => u.code).join(', ');
    if (!['ADMIN', 'SUPERVISOR'].includes(me?.role)) return esc(codes || 'เฉพาะหน่วยหลัก');
    return `<button class="mini" data-master-action="units" data-id="${esc(product.id)}">${esc(codes || '+ หน่วยรับ')}</button>`;
  }
  if (value && typeof value === 'object' && value.action === 'print') {
    return `<button class="mini" data-master-action="print" data-sku="${esc(value.sku)}">Print</button>`;
  }
  if (value && typeof value === 'object' && value.action === 'delete') {
    let actions = '';
    if (typeof activeMaster !== 'undefined' && (me?.role === 'ADMIN' || me?.role === 'SUPERVISOR' && ['products','suppliers','customers'].includes(activeMaster))) actions = '<button class="mini" data-master-action="edit" data-id="'+esc(value.id)+'">แก้ไข</button> ';
    if (typeof activeMaster !== 'undefined' && activeMaster === 'employees' && me?.role === 'ADMIN') actions += '<button class="mini" data-master-action="reset" data-id="'+esc(value.id)+'">รหัสผ่าน</button> ';
    if (typeof me !== 'undefined' && me?.role !== 'ADMIN') return actions || '-';
    return actions + `<button class="mini danger" data-master-action="delete" data-id="${esc(value.id)}" data-label="${esc(value.label)}">Delete</button>`;
  }
  return esc(value);
}
$('masterTable').addEventListener('click', event => {
  const button = event.target.closest('button[data-master-action]');
  if (!button || !$('masterTable').contains(button)) return;
  if (button.dataset.masterAction === 'edit') editMasterRecord(masterRows.find(p => p.id === button.dataset.id));
  if (button.dataset.masterAction === 'reset') passwordDialog(masterRows.find(p => p.id === button.dataset.id));
  if (button.dataset.masterAction === 'print') printLabel(button.dataset.sku);
  if (button.dataset.masterAction === 'units') editReceiveUnits(masterRows.find(p => p.id === button.dataset.id));
  if (button.dataset.masterAction === 'delete') deleteMaster(button.dataset.id, button.dataset.label);
});

async function editReceiveUnits(product) {
  const dialog = document.createElement('dialog');
  dialog.className = 'unit-editor';
  dialog.setAttribute('aria-labelledby', 'unitEditorTitle');
  dialog.innerHTML = `<form>
    <h3 id="unitEditorTitle">หน่วยรับสินค้า</h3>
    <p>${esc(product.sku)} · ${esc(product.name)}</p>
    <p>หน่วยหลัก ${esc(product.unit)} · ระบุจำนวนหน่วยหลักต่อ 1 หน่วยรับ</p>
    <div data-lines></div>
    <button type="button" class="ghost" data-add disabled>+ เพิ่มหน่วยรับ</button>
    <p role="status">กำลังโหลดหน่วยนับ...</p>
    <div class="receive-actions"><button type="button" class="ghost" data-cancel>ยกเลิก</button>
    <button type="submit" disabled>บันทึก</button></div>
  </form>`;
  document.body.append(dialog);
  dialog.onclose = () => dialog.remove();
  dialog.querySelector('[data-cancel]').onclick = () => dialog.close();
  dialog.showModal();
  const form = dialog.querySelector('form');
  const status = form.querySelector('[role=status]');
  const lines = form.querySelector('[data-lines]');
  const add = form.querySelector('[data-add]');
  const save = form.querySelector('[type=submit]');
  let choices;
  try {
    choices = (await api('/api/units') || []).filter(u => u.code !== product.unit);
  } catch (e) {
    status.textContent = e.message;
    return;
  }
  function refresh() {
    const selects = [...lines.querySelectorAll('select')];
    const used = new Set(selects.map(s => s.value));
    for (const select of selects) {
      for (const option of select.options) option.disabled = option.value !== select.value && used.has(option.value);
    }
    add.disabled = selects.length >= choices.length;
    status.textContent = !choices.length ? 'เพิ่มหน่วยอื่นใน Unit Master ก่อน' :
      !selects.length ? 'สินค้านี้จะรับได้เฉพาะหน่วยหลัก' : '';
  }
  function addLine(existing) {
    const row = document.createElement('div');
    row.className = 'unit-editor-row';
    row.innerHTML = `<label>หน่วยรับ<select required>${selectOptions(choices)}</select></label>
      <label>อัตราแปลง (${esc(product.unit)})<input type="number" step="1" min="1" inputmode="numeric" required></label>
      <button type="button" class="ghost">ลบ</button>`;
    const select = row.querySelector('select');
    const factor = row.querySelector('input');
    const used = new Set([...lines.querySelectorAll('select')].map(s => s.value));
    select.value = existing?.code || choices.find(u => !used.has(u.code))?.code || '';
    if (existing?.base_unit === product.unit) factor.value = existing.factor;
    select.onchange = () => { factor.value = ''; refresh(); };
    row.querySelector('button').onclick = () => { row.remove(); refresh(); };
    lines.append(row);
    refresh();
    if (!existing) factor.focus();
  }
  for (const unit of product.receive_units || []) addLine(unit);
  refresh();
  add.onclick = () => addLine();
  save.disabled = false;
  form.onsubmit = async event => {
    event.preventDefault();
    const units = Array.from(lines.children, row => ({
      code: row.querySelector('select').value, factor: row.querySelector('input').valueAsNumber
    }));
    if (units.some(u => !Number.isSafeInteger(u.factor) || u.factor < 1)) {
      status.textContent = 'กรุณาระบุอัตราแปลงเป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป';
      return;
    }
    form.inert = true;
    try {
      await api('/api/product-receive-units/' + encodeURIComponent(product.id), {
        method: 'PUT', body: JSON.stringify({base_unit: product.unit, units})
      });
      dialog.close();
      if (activeMaster === 'products') loadMaster(masterPage);
    } catch (e) {
      status.textContent = e.message;
    } finally {
      form.inert = false;
    }
  };
}

function changeMasterPage(direction) {
  masterPage += direction;
  renderMasterPage();
}
function masterDeleteButton(row){return {action:'delete',id:row.id,label:row.code||row.sku||row.username||'record'}}
function selectOptions(rows,label){return rows.map(x=>`<option value="${esc(x.code)}">${esc(x.code)} - ${esc(x.name||label||'')}</option>`).join('')}
function renderMasterSelect(name,label,source,masters){const dependent=source==='zones';const options=dependent?'':selectOptions(masters[source]||[],label);return `<label>${label}<select id="mf_${name}" data-source="${source}" required${dependent?' disabled':''}><option value="">Select ${label}</option>${options}</select></label>`}
async function openMasterForm(){const d=masterDefs[activeMaster];$('masterFormTitle').textContent='Add '+d.title;let masters={};if(!document.getElementById('masterSelectStyles')){const style=document.createElement('style');style.id='masterSelectStyles';style.textContent='.modal-card select{width:100%;margin-top:6px;padding:12px;border:1px solid #d0d5dd;border-radius:8px;background:#fff;color:#182230;font:inherit;line-height:1.4;cursor:pointer}.modal-card select:focus{outline:2px solid #84adff;outline-offset:1px}.modal-card select:disabled{background:#f2f4f7;color:#98a2b3;cursor:not-allowed}.modal-card input:invalid,.modal-card select:invalid{border-color:#f04438}';document.head.appendChild(style)}if(activeMaster==='zones'||activeMaster==='locations'){const warehouses=await api('/api/warehouses');masters.warehouses=warehouses}if(activeMaster==='locations')masters.zones=await api('/api/zones');$('masterFields').innerHTML=d.fields.map(([n,l,t,source])=>t==='select'?renderMasterSelect(n,l,source,masters):`<label>${l}<input id="mf_${n}" type="${t||'text'}" required ${t==='number'?'step="1" min="0" inputmode="numeric"':''}></label>`).join('');if(activeMaster==='zones')$('mf_warehouse_code').onchange=()=>{};if(activeMaster==='locations')$('mf_warehouse_code').onchange=()=>{const zone=$('mf_zone_code');const warehouse=$('mf_warehouse_code').value;zone.value='';zone.innerHTML='<option value="">Select Zone</option>';if(!warehouse){zone.disabled=true;return}zone.innerHTML+=selectOptions(masters.zones.filter(x=>x.warehouse_code===warehouse),'Zone');zone.disabled=false};if(activeMaster==='products')document.getElementById('mf_max_stock').value='0';if(activeMaster==='employees')employeeMenus();$('masterForm').classList.remove('hidden')}
function closeMasterForm(){$('masterForm').classList.add('hidden')}
async function saveMaster(){const d=masterDefs[activeMaster],body={};for(const [name,label,type] of d.fields){const field=$('mf_'+name);if(!field.value.trim()||!field.checkValidity()){alert((!field.value.trim() ? 'กรุณาระบุ ' + label + '\n' + label + ' is required.' : 'ข้อมูล ' + label + ' ไม่ถูกต้อง\n' + label + ' is invalid.'));field.focus();return}body[name]=type==='number'?Number(field.value):field.value.trim()}if(activeMaster==='employees')body.write_warehouses=document.getElementById('newWarehouseScope').value.split(',').map(x=>x.trim()).filter(Boolean);if(activeMaster==='employees'&&body.role!=='ADMIN')body.menus=[...$('masterFields').querySelectorAll('[name=menus]:checked')].map(x=>x.value);try{await api('/api/'+d.url,{method:'POST',body:JSON.stringify(body)});closeMasterForm();loadMaster()}catch(e){alert(e.message)}}
async function deleteMaster(id,code){if(!id||!confirm(`Delete ${code}?`))return;try{await api('/api/'+masterDefs[activeMaster].url+'/'+encodeURIComponent(id),{method:'DELETE'});loadMaster(masterPage)}catch(e){alert(e.message)}}
