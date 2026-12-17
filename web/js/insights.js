async function systemInfo(){
  const s=await api('/api/system/status');
  toolDialog('สถานะระบบ',plainTable(['รายการ','สถานะ'],[
    ['EasyWMS',s.version],['รุ่นที่ผู้ดูแลแจ้ง',s.available||'ยังไม่ได้กำหนด'],
    ['PostgreSQL',s.database.version],['ขนาดฐานข้อมูล',s.database.size],
    ['ไฟล์สำรองล่าสุดที่มี SHA256',s.last_backup?dateFmt(s.last_backup):'ไม่พบไฟล์หรืออ่านโฟลเดอร์ไม่ได้'],
    ['ผู้รับสิทธิ์',s.license_customer||'ยังไม่ได้ระบุ'],['License',s.license_status+' '+s.license_until]
  ])+'<p>วันหมดอายุใช้แจ้งเตือนเท่านั้น ตรวจการกู้คืนด้วย Restore-Test ก่อนอัปเกรด</p>');
}
async function showInsights(){
  const owner=me;
  if(!hasMenu('reports'))return;
  const {days,summary,top}=await api('/api/reports/insights');
  if(owner!==me)return;
  const peak=Math.max(1,...days.flatMap(d=>[d.receipts,d.issues]));
  const today=days.at(-1);
  const content='<p>วันนี้ · รับ '+today.receipts+' ใบ · เบิก '+today.issues+' ใบ · สินค้าหมด '+summary.empty+' SKU</p>'+
    '<p>มูลค่าตามต้นทุนมาตรฐาน '+esc(summary.amount)+' บาท · ไม่รวม '+summary.unknown+' SKU ที่ยังไม่ได้ตั้งต้นทุน</p>'+
    '<h4>จำนวนเอกสาร 30 วัน · รับเข้า (เขียว) และเบิกออก (น้ำเงิน)</h4>'+
    '<div class="daily-bars">'+days.map(d=>'<span title="'+esc(d.day)+' · รับ '+d.receipts+' เบิก '+d.issues+'">'+
      '<i style="height:'+100*d.receipts/peak+'%"></i><i style="height:'+100*d.issues/peak+'%"></i></span>').join('')+
    '</div><small>'+esc(days[0].day)+' ถึง '+esc(today.day)+' · ไม่นับรายการที่กลับแล้ว</small>'+
    '<h4>สินค้าที่เบิกบ่อยใน 30 วัน</h4>'+plainTable(['SKU','จำนวนใบเบิก'],(top||[]).map(r=>[r.sku,r.frequency]))+
    '<details><summary>ยอดรายวัน</summary>'+plainTable(['วันที่','รับ','เบิก'],days.map(d=>[d.day,d.receipts,d.issues]))+'</details>';
  toolDialog('ภาพรวมทุกคลัง · เวลาไทย',content,true);
}
function costEditor(){
  const panel=toolDialog('ตั้งต้นทุนมาตรฐาน · ใช้ประเมินมูลค่าสต็อกปัจจุบัน',
    '<form><label>SKU<input name="sku" required></label><label>บาทต่อหน่วยฐาน<input name="cost" required type="number" min="0" step="0.01"></label><button type="submit">บันทึก</button></form>');
  submitTool(panel,async data=>{
    await api('/api/standard-cost',{method:'PUT',body:JSON.stringify({sku:data.get('sku'),satang:Math.round(Number(data.get('cost'))*100)})});
  });
}
function workspaceSearch(){
  const pane=toolDialog('ค้นหาและเอกสารของฉัน',
    '<form><input type="search" placeholder="SKU · ชื่อสินค้า · Barcode · เลขเอกสาร · Lot / Serial" aria-label="คำค้น"><label><input type="checkbox"> แสดงเฉพาะรายการเคลื่อนไหวของฉัน</label><button>ค้นหา</button></form><div class="matches"></div>',true);
  const form=pane.querySelector('form');
  form.onsubmit=async e=>{
    e.preventDefault();
    const out=pane.querySelector('.matches');
    out.textContent='กำลังค้นหา...';
    const q=form.elements[0].value.trim();
    const mine=form.elements[1].checked;
    const params=new URLSearchParams({q,mine,limit:50});
    const [products,rows]=await Promise.all([
      !mine&&['master','inventory','receive','adjustment','stockcount','movements'].some(hasMenu)?api('/api/products'):[],
      hasMenu('movements')?api('/api/movements?'+params):[]
    ]).catch(err=>{out.textContent=err.message;return [null,null];});
    if(!products&&!rows)return;
    const matches=(products||[]).filter(p=>[p.name,p.sku,p.barcode].some(s=>s?.toLowerCase().includes(q.toLowerCase()))).slice(0,50);
    out.innerHTML='<p>แสดงสูงสุดหมวดละ 50 รายการตามสิทธิ์</p>'+
      (mine?'':plainTable(['SKU','ชื่อสินค้า','Barcode'],matches.map(p=>[p.sku,p.name,p.barcode])))+
      plainTable(['วันที่','เอกสาร','SKU','จุดเก็บ','Lot','ประเภท','ผู้ทำ'],(rows||[]).slice(0,50).map(r=>[dateFmt(r.created_at),r.reference,r.product?.sku,r.location?.code,r.lot_no,r.type,r.created_by]));
  };
}
function setupNavigation(){
  const buttons=[...document.querySelectorAll('.nav')];
  const saved=localStorage.getItem('easywms:page:'+me.id);
  for(const b of buttons){
    if(!b.dataset.remember){
      b.dataset.remember='yes';
      b.addEventListener('click',()=>{if(hasMenu(b.dataset.page))localStorage.setItem('easywms:page:'+me.id,b.dataset.page);});
    }
  }
  if(!$('viewInsights')){
    const b=workAction('ยอดวันนี้ · มูลค่าสต็อก · กราฟ 30 วัน',showInsights);
    b.id='viewInsights';
    $('dashboard').querySelector('.cards').after(b);
  }
  $('viewInsights').hidden=!hasMenu('reports');
  return buttons.find(b=>b.dataset.page===saved&&hasMenu(saved))||buttons.find(b=>hasMenu(b.dataset.page));
}
