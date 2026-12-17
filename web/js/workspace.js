const draftButtons={}, draftNames={receive:'รับเข้า',issue:'เบิกออก',count:'ตรวจนับ',transfer:'โอนย้าย',adjustment:'ปรับยอด'};
const draftPage=kind=>kind==='count'?'stockcount':kind;
function draftRequest(kind,row,body){
  return api('/api/drafts/'+kind+(row?.id?'?id='+encodeURIComponent(row.id):''),
    body?{method:'POST',body:JSON.stringify({...body,revision:row?.revision||0})}:{});
}
function legacyPayload(kind){
  try{return localStorage.getItem(draftKey(kind));}catch{return null;}
}
function clearLegacy(d){
  if(!d.legacy)return;
  try{if(localStorage.getItem(d.key)===d.legacy)localStorage.removeItem(d.key);}
  catch{documentNotice('ลบร่างเดิมในเครื่องไม่ได้',true);}
}
function workDialog(title){
  const dialog=document.createElement('dialog');
  dialog.className='work-panel';
  dialog.innerHTML='<button class="ghost" style="float:right">ปิด</button><h2></h2><section></section>';
  dialog.querySelector('button').onclick=()=>dialog.close();
  dialog.querySelector('h2').textContent=title;
  dialog.onclose=()=>dialog.remove();
  document.body.append(dialog);
  dialog.showModal();
  return dialog;
}
function workAction(label,run){
  const b=document.createElement('button');
  b.textContent=label;
  b.type='button';
  b.onclick=async()=>{
    b.disabled=true;
    try{await run();}catch(e){alert(e.message);}finally{b.disabled=false;}
  };
  return b;
}
async function refreshDrafts(kind){
  const owner=me;
  if(!hasMenu(draftPage(kind)))return;
  const b=draftButtons[kind].open;
  try{
    const rows=await draftRequest(kind);
    if(owner!==me)return;
    const count=rows.length+Number(!!legacyPayload(kind));
    b.textContent='เปิดร่าง ('+count+')';
    b.disabled=count===0;
    b.title=count?'เปิดร่างของฉัน':'สร้างเอกสารแล้วกดบันทึกร่างก่อน';
  }catch{
    b.disabled=false;
    b.textContent='เปิดร่าง';
    b.title='ลองเชื่อมต่ออีกครั้ง';
  }
}
async function chooseDraft(kind){
  const owner=me, legacy=legacyPayload(kind);
  let rows=[];
  try{rows=await draftRequest(kind);}
  catch(e){documentNotice(e.message,true);}
  if(!me||me!==owner)return;
  if(legacy)rows.push({payload:legacy,title:'ร่างเดิมในเครื่องนี้'});
  if(!rows.length){refreshDrafts(kind);return;}
  const dialog=workDialog('ร่างของฉัน · '+draftNames[kind]);
  for(const row of rows){
    const line=document.createElement('div');
    const label=document.createElement('span');
    label.textContent=(row.title||'ไม่มีเลขอ้างอิง')+(row.id?' · '+new Date(row.updated_at).toLocaleString('th-TH'):'');
    line.append(label,workAction('เปิด',async()=>{
      const saved=row.id?(await draftRequest(kind,row))[0]:row;
      if(!saved)throw Error('ไม่พบร่างนี้แล้ว');
      if(me!==owner||!dialog.open)return;
      dialog.close();
      await beginDocument(kind,saved);
    }),workAction('ลบ',async()=>{
      if(!confirm('ลบร่างนี้ถาวร?'))return;
      if(row.id)await draftRequest(kind,row,{remove:true});
      else clearLegacy({legacy,key:draftKey(kind)});
      line.remove();
      refreshDrafts(kind);
      if(!dialog.querySelector('section div'))dialog.close();
    }));
    dialog.querySelector('section').append(line);
  }
}
function refreshWorkspace(){
  if(!me)return;
  Object.keys(draftButtons).forEach(refreshDrafts);
  refreshAlerts();
}
function initWorkspace(){
  setupGuide();
  if(!$('issueRotation')){
    $('issueItems').insertAdjacentHTML('beforebegin','<label>เรียง Lot แนะนำ<select id="issueRotation"><option value="FEFO">FEFO · หมดอายุก่อน</option><option value="FIFO">FIFO · รับครั้งแรกก่อน (รวมทุกคลัง)</option></select></label>');
    $('issueRotation').onchange=()=>filterIssueProducts();
  }
  if(!$('alertCenter')){
    const b=workAction('แจ้งเตือน',()=>refreshAlerts(true));
    b.id='alertCenter';
    $('currentUser').after(b);
  }
  $('alertCenter').hidden=!hasMenu('dashboard');
  $('alertCenter').textContent='แจ้งเตือน';
  refreshWorkspace();
}
async function refreshAlerts(show=false){
  if(!hasMenu('dashboard'))return;
  const owner=me;
  try{
    const data=await api('/api/alerts');
    if(owner!==me)return;
    $('alertCenter').textContent='แจ้งเตือน ('+(data.low+data.expiring+data.pending)+')';
    if(!show)return;
    const panel=workDialog('แจ้งเตือนคลังสินค้า');
    for(const [title,count,page] of [['ถึงจุดสั่งซื้อหรือต่ำกว่า (SKU)',data.low,'inventory'],['หมดอายุหรือเหลือไม่เกิน 30 วัน (จุดเก็บ / Lot)',data.expiring,'lots'],['เอกสารรออนุมัติ',data.pending,'adjustment']]){
      const line=document.createElement('div');
      line.textContent=title+' · '+count;
      if(hasMenu(page))line.append(workAction('ดูรายการ',()=>{
        panel.close();
        if(page==='adjustment')document.querySelector('.nav[data-page="'+page+'"]').click();
        else return stockAlerts(page==='lots');
      }));
      panel.querySelector('section').append(line);
    }
  }catch(e){if(show)throw e;}
}
window.addEventListener('focus',refreshWorkspace);
setInterval(()=>{if(me&&!document.hidden)refreshAlerts();},60000);
setInterval(()=>{
  if(!me||!currentDocument||issueSaving||countSaving||$('receiveFields').inert||$('transferFields').inert)return;
  saveDraft(true);
},15000);
