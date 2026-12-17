const pageGuide={
 dashboard:['Dashboard','ดูยอดปัจจุบัน เปิดแจ้งเตือนเพื่อดูสินค้าที่ต้องตรวจสอบ เลือกกราฟ 30 วันหากมีสิทธิ์รายงาน','Check alerts and current balances. Reports users can open the 30-day chart.'],
 reports:['Reports','เลือกเกณฑ์วันและกรองรายงานตาม SKU หรือ Lot แล้วส่งออกข้อมูลที่กรอง','Set aging thresholds and filter by SKU or lot before exporting.'],
 master:['Master data','เพิ่มสินค้าและรหัสจุดเก็บก่อนรับเข้า ใช้เครื่องมือเพื่อดาวน์โหลดแม่แบบ Excel','Create products and locations first. Download the Excel template from Tools.'],
 inventory:['Inventory','ค้นหา SKU หรือรหัสจุดเก็บ ยอดจริงรวมสินค้าที่จองและกักตรวจ','Search SKU or location. On-hand balances include reservations and QC holds.'],
 lots:['Lots / expiry','ค้นหา Lot หรือ Serial ดูวันหมดอายุและคงเหลือแยกจุดเก็บ','Search by lot or serial to check expiry and quantity at each location.'],
 receive:['Receive','เพิ่มสินค้า ระบุจุดเก็บและจำนวน หากติดตาม Serial ให้กรอกในช่อง Lot ทีละชิ้น','Add SKU, location and quantity. Enter one serial per line in the Lot field.'],
 issue:['Issue','เลือกจุดเก็บ สแกนสินค้า เลือก Lot ตรวจจำนวนและเพิ่มเข้ารายการ หากส่งตาม SO ให้ทำใบงานในเครื่องมือ','Select location, scan SKU, choose lot and add the quantity. Ship reserved sales orders through Tools.'],
 transfer:['Transfer','เลือกต้นทางและปลายทางที่มีสิทธิ์แก้ไข ตรวจ Lot และจำนวนก่อนโอน','Choose an authorized source and destination. Verify lot and quantity before transfer.'],
 stockcount:['Stock count','เลือกจุดเก็บและ Lot สแกนสินค้า ใส่จำนวนจริง รวมถึงศูนย์เมื่อไม่พบสินค้า','Select location and lot, scan the item and record the actual quantity, including zero.'],
 adjustment:['Adjustments','ตรวจส่วนต่างและเหตุผลก่อนอนุมัติ ยอดจะเปลี่ยนต่อเมื่ออนุมัติสำเร็จ','Verify the difference and reason. Balances change only after approval.'],
 movements:['Movements','ค้นหาเลขที่เอกสารหรือ Lot ระบุช่วงวันที่ และส่งออก Excel ตามตัวกรอง','Search by reference or lot, set a date range and export filtered rows to Excel.']
};
function guideLanguage(en){
  localStorage.setItem('easywms:language:'+me.id,en?'en':'th');
  for(const b of document.querySelectorAll('.nav')){
    const key=b.dataset.page;
    const name=en?pageGuide[key][0]:menuLabels[key];
    b.querySelector('span').textContent=name;
    b.setAttribute('aria-label',name);
    b.title=name;
    titles[key][0]=name;
    if(b.classList.contains('active'))$('pageTitle').textContent=name;
  }
  $('pageGuide').textContent=en?'Help':'วิธีใช้';
}
function activeGuide(){
  const key=document.querySelector('.nav.active')?.dataset.page;
  if(!pageGuide[key])return;
  const en=localStorage.getItem('easywms:language:'+me.id)==='en';
  const panel=workDialog(en?pageGuide[key][0]:menuLabels[key]);
  const guide=panel.querySelector('section');
  const line=document.createElement('p');
  line.textContent=pageGuide[key][en?2:1];
  guide.append(line);
  if(['receive','issue','transfer','stockcount','adjustment'].includes(key)){
    const note=document.createElement('p');
    note.textContent=en?'Save a draft to resume later. Changes are checked every 15 seconds. Drafts do not change stock.':'บันทึกร่างไว้ทำต่อโดยไม่เปลี่ยนสต็อก ระบบตรวจการเปลี่ยนแปลงทุก 15 วินาที ตรวจเวลาที่ปุ่มก่อนออก';
    guide.append(note);
  }
  guide.append(workAction(en?'เปลี่ยนเมนูและคู่มือเป็นภาษาไทย':'English menus & help',()=>{
    guideLanguage(!en);panel.close();activeGuide();
  }));
}
function setupGuide(){
  if(!$('pageGuide')){
    const help=workAction('วิธีใช้',activeGuide);
    help.id='pageGuide';
    help.className='ghost';
    $('pageSub').after(help);
    $('iSku').addEventListener('keydown',e=>{
      if(e.key!=='Enter')return;
      e.preventDefault();
      filterIssueProducts();
      if(issueChoices.length===1){$('iQty').focus();$('iQty').select();}
      else if(issueChoices.length>1)document.querySelector('[name=issueChoice]')?.focus();
      else documentNotice('ไม่พบสินค้าที่จุดเก็บนี้',true);
    });
  }
  guideLanguage(localStorage.getItem('easywms:language:'+me.id)==='en');
}
