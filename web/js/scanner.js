async function exportProducts(){try{const b=await api('/api/products/export');const u=URL.createObjectURL(b),a=document.createElement('a');a.href=u;a.download='products.csv';a.click();URL.revokeObjectURL(u)}catch(e){alert(e.message)}}async function importProducts(file){if(!file)return;const fd=new FormData();fd.append('file',file);try{const d=await api('/api/products/import',{method:'POST',body:fd});alert(`${d.message}: ${d.rows} rows`);loadMaster()}catch(e){alert(e.message)}finally{$('csvFile').value=''}}
async function printLabel(sku) {
  const w = window.open('', '_blank', 'width=760,height=480');
  if (!w) { alert('Please allow pop-ups to print labels.'); return; }
  let imageURL;
  try {
    w.document.body.textContent = 'Loading label...';
    const [p, barcode] = await Promise.all([api('/api/products/' + encodeURIComponent(sku) + '/label'), api('/api/products/' + encodeURIComponent(sku) + '/barcode')]);
    if (w.closed) return;
    imageURL = URL.createObjectURL(barcode);
    w.document.open();
    w.document.write(`<!doctype html><html><head><meta charset="utf-8"><title>Label ${esc(p.sku)}</title><style>body{font-family:Arial;padding:20px}.label{border:1px solid #111;padding:20px;width:max-content}h1{font-size:24px;margin:0 0 8px}.barcode{display:block;margin-top:16px;image-rendering:pixelated}.value{font-family:monospace;text-align:center;margin:4px 0 16px}@media print{body{padding:0}button{display:none}}</style></head><body><div class="label"><h1>${esc(p.sku)}</h1><div>${esc(p.name)}</div><img class="barcode" alt="Code 128 barcode"><div class="value">${esc(p.barcode || p.sku)}</div><div>Unit: ${esc(p.unit)}</div></div><button type="button">Print</button></body></html>`);
    w.document.close();
    w.document.querySelector('button').onclick = () => w.print();
    const img = w.document.querySelector('img');
    await new Promise((resolve, reject) => {
      img.onload = resolve;
      img.onerror = () => reject(new Error('Unable to load barcode image'));
      img.src = imageURL;
    });
    URL.revokeObjectURL(imageURL);
    imageURL = null;
    if (!w.closed) w.print();
  } catch (e) {
    if (imageURL) URL.revokeObjectURL(imageURL);
    if (!w.closed) w.close();
    alert(e.message);
  }
}

function openScanner(target){scanTarget=target;$('scannerModal').classList.remove('hidden');$('scannerHint').textContent=('BarcodeDetector'in window)?'กด Start Camera แล้วสแกน Barcode / QR':'Browser นี้ไม่มี BarcodeDetector — ใช้ Chrome/Edge รุ่นใหม่หรือ USB Scanner'}async function startScanner(){if(!navigator.mediaDevices?.getUserMedia){$('scannerHint').textContent='Camera API not available';return}try{scanStream=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:'environment'}}});$('scannerVideo').srcObject=scanStream;if(!('BarcodeDetector'in window))return;const detector=new BarcodeDetector({formats:['qr_code','code_128','code_39','ean_13','ean_8','upc_a','upc_e']});scanTimer=setInterval(async()=>{try{const codes=await detector.detect($('scannerVideo'));if(codes.length){$(scanTarget).value=codes[0].rawValue;$(scanTarget).dispatchEvent(new Event('input',{bubbles:true}));closeScanner()}}catch{}},500)}catch(e){$('scannerHint').textContent=e.message}}function closeScanner(){clearInterval(scanTimer);scanTimer=null;if(scanStream)scanStream.getTracks().forEach(t=>t.stop());scanStream=null;$('scannerVideo').srcObject=null;$('scannerModal').classList.add('hidden')}
