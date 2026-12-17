# EasyWMS 3.1 · API กลางสำหรับ ERP

ใช้ URL ของบริษัทผ่าน HTTPS ในระบบจริง ตัวอย่างด้านล่างใช้ PowerShell กับฐานทดสอบเท่านั้น ให้ผู้ดูแลสร้างบัญชีพนักงานแยกสำหรับ ERP กำหนดเมนูและคลังที่เขียนได้ สิทธิ์อ่านข้อมูลสต็อกยังครอบคลุมทุกคลัง

## เข้าระบบและอ่านข้อมูล

```powershell
$base = 'http://127.0.0.1:8080/api'
$cred = Get-Credential
$login = @{username=$cred.UserName;password=$cred.GetNetworkCredential().Password} | ConvertTo-Json
$session = Invoke-RestMethod "$base/login" -Method Post -Body ([Text.Encoding]::UTF8.GetBytes($login)) -ContentType 'application/json'
$headers = @{Authorization="Bearer $($session.token)"}
Invoke-RestMethod "$base/access" -Headers $headers
Invoke-RestMethod "$base/inventory" -Headers $headers
Invoke-RestMethod "$base/inventory-lots" -Headers $headers
Invoke-RestMethod "$base/orders/PO?closed=true&offset=0" -Headers $headers
```

GET /orders/{kind} ให้ข้อมูล 100 ใบต่อหน้า เรียงตามเวลาปรับปรุงล่าสุด เลื่อน offset ทีละ 100 ค่าเริ่มต้นแสดงเฉพาะงานค้าง ใช้ closed=true เพื่อรวมงานที่เสร็จและยกเลิก ระบบไม่ส่ง webhook ออก ERP ควรเทียบ id และ updated_at เมื่อดึงข้อมูลซ้ำ ยอด inventory เป็นยอดจริง ยังไม่หักยอดจอง

## สร้างใบงานและรับบางส่วน

```powershell
function Send-WarehouseOrder([string]$Kind,[hashtable]$Data,[guid]$RequestId) {
    $h = $headers.Clone()
    $h['Idempotency-Key'] = $RequestId.ToString()
    $json = $Data | ConvertTo-Json -Compress
    Invoke-RestMethod "$base/orders/$Kind" -Method Post -Headers $h -Body ([Text.Encoding]::UTF8.GetBytes($json)) -ContentType 'application/json'
}
$createId = [guid]::NewGuid()
$body = @{action='create';reference='ERP-PO-100-01';sku='SKU1';location='A01';party='SUP1';qty=10;lot='L1';expiry='2028-01-31T00:00:00Z'}
$order = Send-WarehouseOrder PO $body $createId
$receiveId = [guid]::NewGuid()
$part = @{action='post';id=$order.id;status=$order.status;done=$order.done;qty=4}
$result = Send-WarehouseOrder PO $part $receiveId
```

ใช้รหัสสินค้าจุดเก็บและคู่ค้าที่มีอยู่จริงในฐานทดสอบ หนึ่งใบงานต่อหนึ่ง SKU จุดเก็บ และ Lot แยกเลขอ้างอิงด้วยเลขบรรทัดเมื่อ ERP มีหลายรายการ เลขอ้างอิงต้องไม่ซ้ำทุกประเภท จำนวนเป็นหน่วยฐานจำนวนเต็มบวก ละ lot และ expiry ได้เมื่อไม่มี Lot ใช้ Lot เป็น Serial สำหรับสินค้าที่เปิดติดตามรายชิ้น

| kind | สิทธิ์เมนู | party | ลำดับ action |
| --- | --- | --- | --- |
| PO | receive | รหัสผู้ขาย | create → post ตามจำนวนที่รับจนเต็ม |
| SO | issue | รหัสลูกค้า | create จอง → pick → pack → post เต็มจำนวนพร้อม tracking |
| CUSTOMER_RETURN | receive | รหัสลูกค้า | create → post เพิ่มสต็อก |
| SUPPLIER_RETURN | issue | รหัสผู้ขาย | create → post ลดสต็อก |
| QC | adjustment | เหตุผล | create กัก → release โดย ADMIN หรือ SUPERVISOR |

หลัง create ให้ส่ง id, status และ done ล่าสุดทุกครั้ง cancel ยกเลิกยอดที่ยังไม่ได้ทำรายการ ไม่กลับรายการที่ลงไปแล้ว การคืนสร้างใบงานใหม่ อ้างอิงใบเดิมในเลขที่ใบคืนและตรวจจำนวนก่อนรับ ระบบยังไม่จับคู่ใบคืนอัตโนมัติ

ทุก POST ที่กระทบสต็อกต้องสร้าง Idempotency-Key เป็น UUID ต่อคำสั่ง เก็บคีย์และ JSON ที่ส่งจริงใน ERP เมื่อไม่ทราบผลหรือได้ 5xx ให้ส่งคำขอเดิมด้วยคีย์เดิมและบัญชีเดิม ห้ามเปลี่ยนลำดับข้อมูลใน JSON เมื่อส่งซ้ำ ตรวจผลก่อนออกคีย์ใหม่ 400 ตรวจข้อมูลและสถานะใบงาน 401 เข้าระบบใหม่ 403 ตรวจสิทธิ์ 409 ตรวจยอดพร้อมใช้หรือคีย์ที่เคยใช้ 429 รอตาม Retry-After

API เดิมสำหรับรายการตรง ได้แก่ POST /receive, /issue, /transfer, /stock-count, /adjustments และ GET /movements?q=... อย่าส่งรายการตรงซ้ำกับใบงานที่ post แล้ว ดูตัวอย่าง payload ใน README ของซอร์สโค้ด
