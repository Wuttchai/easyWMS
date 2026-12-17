const orderKinds={
  PO:['ใบสั่งซื้อ','receive','ผู้ขาย'],
  SO:['ใบสั่งขาย','issue','ลูกค้า'],
  CUSTOMER_RETURN:['รับคืนจากลูกค้า','receive','ลูกค้า'],
  SUPPLIER_RETURN:['ส่งคืนผู้ขาย','issue','ผู้ขาย'],
  QC:['กักสินค้าตรวจคุณภาพ','adjustment','เหตุผล']
};
const orderStates={OPEN:'รอดำเนินการ',RESERVED:'จองแล้ว',PICKED:'หยิบแล้ว',PACKED:'บรรจุแล้ว',HOLD:'กักตรวจ',DONE:'เสร็จสิ้น',CANCELLED:'ยกเลิกยอดค้าง',RELEASED:'ปล่อยแล้ว'};
function orderHome(){
  const panel=workDialog('ใบงานคลังสินค้า');
  for(const [kind,[label,menu]] of Object.entries(orderKinds)){
    if(hasMenu(menu))panel.querySelector('section').append(workAction(label,async()=>{
      await orderList(kind);
      panel.close();
    }));
  }
}
async function orderList(kind,offset=0,closed=false){
  const owner=me;
  const url='/api/orders/'+kind;
  const rows=await api(url+'?offset='+offset+'&closed='+closed);
  if(me!==owner)return;
  const panel=workDialog(orderKinds[kind][0]);
  const list=panel.querySelector('section');
  const reload=async(start=offset,all=closed)=>{
    await orderList(kind,start,all);
    panel.close();
  };
  const post=async body=>{
    await api(url,{method:'POST',body:JSON.stringify(body)});
    panel.close();
    refreshWorkspace();
    if(hasMenu('dashboard'))loadDashboard();
    await orderList(kind,0,closed);
  };
  const tools=document.createElement('div');
  if(kind==='SO'&&rows.some(r=>r.status==='RESERVED')){
    tools.append(workAction('พิมพ์ใบหยิบหน้านี้',()=>{
      const w=window.open('','_blank');
      if(!w)throw Error('กรุณาอนุญาตหน้าต่างพิมพ์');
      const picks=rows.filter(r=>r.status==='RESERVED').sort((a,b)=>a.location.code.localeCompare(b.location.code));
      w.document.write('<!doctype html><html lang="th"><title>Picking List</title><style>body{font:14px Tahoma}table{width:100%;border-collapse:collapse}td,th{border:1px solid #ccc;padding:10px}tr{break-inside:avoid}</style><h2>ใบหยิบสินค้า · '+esc(new Date().toLocaleString('th-TH'))+'</h2>'+
        plainTable(['จุดเก็บ','ใบสั่งขาย','SKU','Lot / Serial','จำนวน','หน่วย','ตรวจ'],picks.map(r=>[r.location.code,r.reference,r.product.sku,r.lot,r.qty,r.product.unit,'☐']))+'</html>');
      w.document.close();w.print();
    }));
  }
  tools.append(workAction('+ สร้างใบงาน',()=>{
    const create=workDialog(orderKinds[kind][0]+' · หนึ่ง SKU ต่อใบ');
    const box=create.querySelector('section');
    box.innerHTML='<form><label>เลขที่ใบงาน (ห้ามซ้ำ)<input name="reference" required maxlength="50"></label>'+
      '<label>'+(kind==='QC'?'เหตุผล':'รหัส'+orderKinds[kind][2])+'<input name="party" required></label>'+
      '<label>SKU<input name="sku" required></label><label>รหัสจุดเก็บ<input name="location" required></label>'+
      '<label>Lot (เว้นว่างสำหรับสินค้าไม่มี Lot)<input name="lot"></label>'+
      (orderKinds[kind][1]==='receive'?'<label>วันหมดอายุ<input name="expiry" type="date"></label>':'')+
      '<label>จำนวนหน่วยฐาน<input name="qty" type="number" min="1" step="1" required></label>'+
      '<button type="submit">'+(kind==='SO'?'จองสินค้า':kind==='QC'?'กักสินค้า':'สร้างใบงาน')+'</button></form>';
    const form=box.querySelector('form');
    form.onsubmit=async e=>{
      e.preventDefault();
      const body=Object.fromEntries(new FormData(form));
      body.qty=Number(body.qty);
      body.expiry=body.expiry?body.expiry+'T00:00:00Z':null;
      form.querySelector('button').disabled=true;
      try{await post({...body,action:'create'});create.close();}
      catch(e){alert(e.message);}
      finally{form.querySelector('button').disabled=false;}
    };
  }),workAction(closed?'เฉพาะงานค้าง':'รวมประวัติ',()=>reload(0,!closed)));
  list.append(tools);
  if(!rows.length)list.append('ไม่มีใบงานในหน้านี้');
  for(const r of rows){
    const line=document.createElement('div');
    const detail=document.createElement('span');
    detail.textContent=[r.reference,orderStates[r.status],r.party,r.product.sku,r.location.code,r.lot||'ไม่มี Lot',r.done+'/'+r.qty+' '+r.product.unit,r.tracking].filter(Boolean).join(' · ');
    line.append(detail);
    const act=(label,action)=>line.append(workAction(label,async()=>{
      const cmd={id:r.id,action,status:r.status,done:r.done};
      if(action==='post'){
        cmd.qty=r.qty-r.done;
        if(kind==='SO'){
          cmd.tracking=prompt('เลขติดตามการจัดส่ง');
          if(!cmd.tracking)return;
        }else{
          cmd.qty=Number(prompt('จำนวนหน่วยฐานที่ทำรายการครั้งนี้',cmd.qty));
          if(!cmd.qty)return;
        }
      }
      if(confirm(label+' · '+r.reference+(cmd.qty?' · '+cmd.qty+' '+r.product.unit:'')+'?'))await post(cmd);
    }));
    if(r.status==='RESERVED')act('ยืนยันหยิบ','pick');
    if(r.status==='PICKED')act('ยืนยันบรรจุ','pack');
    if(r.status==='PACKED')act('ส่งและตัดสต็อก','post');
    if(r.status==='OPEN')act(kind==='SUPPLIER_RETURN'?'ส่งคืนและตัดสต็อก':'รับเข้าสต็อก','post');
    if(r.status==='HOLD'&&me.role!=='WAREHOUSE')act('ปล่อยสินค้า','release');
    if(['OPEN','RESERVED','PICKED','PACKED'].includes(r.status))act('ยกเลิกยอดค้าง','cancel');
    list.append(line);
  }
  if(offset)list.append(workAction('ก่อนหน้า',()=>reload(offset-100)));
  if(rows.length===100)list.append(workAction('ถัดไป',()=>reload(offset+100)));
}
