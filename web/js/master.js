const masterDefs={
 products:{title:'Product Master',sub:'สินค้า, Barcode, Category, Storage Type',url:'products',fields:[['sku','SKU'],['name','Product Name'],['barcode','Barcode'],['unit','Unit'],['category_code','Category'],['storage_type','Storage Type'],['min_stock','Min Stock','number']],headers:['SKU','Name','Barcode','Unit','Category','Storage','Min','Label','Action'],row:x=>[x.sku,x.name,x.barcode||'-',x.unit,x.category_code||'-',x.storage_type||'-',fmt(x.min_stock),{action:'print',sku:x.sku},masterDeleteButton(x)]},
 warehouses:{title:'Warehouse Master',sub:'คลังสินค้า',url:'warehouses',fields:[['code','Code'],['name','Name'],['address','Address']],headers:['Code','Name','Address','Action'],row:x=>[x.code,x.name,x.address||'-',masterDeleteButton(x)]},
 zones:{title:'Zone Master',sub:'พื้นที่ภายในคลัง',url:'zones',fields:[['warehouse_code','Warehouse','select','warehouses'],['code','Code'],['name','Name']],headers:['Warehouse','Code','Name','Action'],row:x=>[x.warehouse_code,x.code,x.name,masterDeleteButton(x)]},
 locations:{title:'Location Master',sub:'Rack / Bay / Bin',url:'locations',fields:[['warehouse_code','Warehouse','select','warehouses'],['zone_code','Zone','select','zones'],['code','Code'],['name','Name']],headers:['Warehouse','Zone','Code','Name','Action'],row:x=>[x.warehouse_code,x.zone_code,x.code,x.name||'-',masterDeleteButton(x)]},
 units:{title:'Unit Master',sub:'หน่วยนับ',url:'units',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 categories:{title:'Category Master',sub:'หมวดสินค้า',url:'categories',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 storageTypes:{title:'Storage Type',sub:'ประเภทการจัดเก็บ',url:'storage-types',fields:[['code','Code'],['name','Name']],headers:['Code','Name','Action'],row:x=>[x.code,x.name,masterDeleteButton(x)]},
 reasonCodes:{title:'Reason Code',sub:'เหตุผล Movement / Adjustment',url:'reason-codes',fields:[['code','Code'],['name','Name'],['movement_type','Movement Type']],headers:['Code','Name','Type','Action'],row:x=>[x.code,x.name,x.movement_type,masterDeleteButton(x)]},
 employees:{title:'User / Employee',sub:'User + Role Permission',url:'employees',fields:[['code','Code'],['name','Name'],['username','Username'],['password','Password'],['role','Role'],['email','Email']],headers:['Code','Name','Username','Role','Email','Active','Action'],row:x=>[x.code,x.name,x.username,x.role,x.email||'-',x.active?'Yes':'No',masterDeleteButton(x)]},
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
  if (value && typeof value === 'object' && value.action === 'print') {
    return `<button class="mini" data-master-action="print" data-sku="${esc(value.sku)}">Print</button>`;
  }
  if (value && typeof value === 'object' && value.action === 'delete') {
    return `<button class="mini danger" data-master-action="delete" data-id="${esc(value.id)}" data-label="${esc(value.label)}">Delete</button>`;
  }
  return esc(value);
}
$('masterTable').addEventListener('click', event => {
  const button = event.target.closest('button[data-master-action]');
  if (!button || !$('masterTable').contains(button)) return;
  if (button.dataset.masterAction === 'print') printLabel(button.dataset.sku);
  if (button.dataset.masterAction === 'delete') deleteMaster(button.dataset.id, button.dataset.label);
});

function changeMasterPage(direction) {
  masterPage += direction;
  renderMasterPage();
}
function masterDeleteButton(row){return {action:'delete',id:row.id,label:row.code||row.sku||row.username||'record'}}
function selectOptions(rows,label){return rows.map(x=>`<option value="${esc(x.code)}">${esc(x.code)} - ${esc(x.name||label||'')}</option>`).join('')}
function renderMasterSelect(name,label,source,masters){const dependent=source==='zones';const options=dependent?'':selectOptions(masters[source]||[],label);return `<label>${label}<select id="mf_${name}" data-source="${source}" required${dependent?' disabled':''}><option value="">Select ${label}</option>${options}</select></label>`}
async function openMasterForm(){const d=masterDefs[activeMaster];$('masterFormTitle').textContent='Add '+d.title;let masters={};if(!document.getElementById('masterSelectStyles')){const style=document.createElement('style');style.id='masterSelectStyles';style.textContent='.modal-card select{width:100%;margin-top:6px;padding:12px;border:1px solid #d0d5dd;border-radius:8px;background:#fff;color:#182230;font:inherit;line-height:1.4;cursor:pointer}.modal-card select:focus{outline:2px solid #84adff;outline-offset:1px}.modal-card select:disabled{background:#f2f4f7;color:#98a2b3;cursor:not-allowed}.modal-card input:invalid,.modal-card select:invalid{border-color:#f04438}';document.head.appendChild(style)}if(activeMaster==='zones'||activeMaster==='locations'){const warehouses=await api('/api/warehouses');masters.warehouses=warehouses}if(activeMaster==='locations')masters.zones=await api('/api/zones');$('masterFields').innerHTML=d.fields.map(([n,l,t,source])=>t==='select'?renderMasterSelect(n,l,source,masters):`<label>${l}<input id="mf_${n}" type="${t||'text'}" required ${t==='number'?'step="0.01"':''}></label>`).join('');if(activeMaster==='zones')$('mf_warehouse_code').onchange=()=>{};if(activeMaster==='locations')$('mf_warehouse_code').onchange=()=>{const zone=$('mf_zone_code');const warehouse=$('mf_warehouse_code').value;zone.value='';zone.innerHTML='<option value="">Select Zone</option>';if(!warehouse){zone.disabled=true;return}zone.innerHTML+=selectOptions(masters.zones.filter(x=>x.warehouse_code===warehouse),'Zone');zone.disabled=false};$('masterForm').classList.remove('hidden')}
function closeMasterForm(){$('masterForm').classList.add('hidden')}
async function saveMaster(){const d=masterDefs[activeMaster],body={};for(const [name,label,type] of d.fields){const field=$('mf_'+name);if(!field.value.trim()||!field.checkValidity()){alert((!field.value.trim() ? 'กรุณาระบุ ' + label + '\n' + label + ' is required.' : 'ข้อมูล ' + label + ' ไม่ถูกต้อง\n' + label + ' is invalid.'));field.focus();return}body[name]=type==='number'?Number(field.value):field.value.trim()}try{await api('/api/'+d.url,{method:'POST',body:JSON.stringify(body)});closeMasterForm();loadMaster()}catch(e){alert(e.message)}}
async function deleteMaster(id,code){if(!id||!confirm(`Delete ${code}?`))return;try{await api('/api/'+masterDefs[activeMaster].url+'/'+encodeURIComponent(id),{method:'DELETE'});loadMaster(masterPage)}catch(e){alert(e.message)}}
