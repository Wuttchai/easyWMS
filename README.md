# EasyWMS 1.0 Commercial Edition · รุ่นทดสอบก่อนส่งมอบ

ระบบจัดการคลังสินค้าสำหรับ SME / โรงงาน พัฒนาด้วย **Go + Gin + GORM + PostgreSQL + Vanilla JS** ไม่ต้องติดตั้ง Node/NPM สำหรับการรันระบบ

คู่มือรุ่น 1.0 สำหรับการติดตั้งแยกบริษัท การสำรองข้อมูล และการตรวจรับอยู่ใน [PILOT.md](PILOT.md) ขั้นตอนเดโมและรหัสตัวอย่างด้านล่างใช้กับฐานพัฒนาเท่านั้น

## คุณสมบัติหลัก

- Login + signed token (JWT-style HMAC token) และ Role
  - `ADMIN`
  - `SUPERVISOR`
  - `WAREHOUSE`
- Master Data
  - Product + Barcode
  - Warehouse / Zone / Location
  - Unit / Category / Storage Type / Reason Code
  - Supplier / Customer
  - User / Employee
- Receive / Issue / Stock Transfer
- Inventory by Location
- **Lot / Batch / MFG Date / Expiry Date** ตอน Receive/Issue
- Lot Inventory
- Stock Count
- **Adjustment Approval Workflow**
  - Stock Count พบส่วนต่าง -> สร้าง Adjustment `PENDING`
  - Stock ยังไม่เปลี่ยน
  - ADMIN/SUPERVISOR Approve -> Stock เปลี่ยน + Movement ถูกสร้าง
  - Reject -> Stock ไม่เปลี่ยน
- Manual Adjustment Request
- Stock Movement / Audit Trail + Created By
- Product CSV Import / Export
- Product Label Print
- Mobile Camera Barcode / QR demo ผ่าน Browser `BarcodeDetector` (ถ้า Browser รองรับ)
- Demo Seed Data

## Demo Accounts

| Username | Password | Role |
|---|---|---|
| `admin` | `admin` | ADMIN |
| `supervisor` | `supervisor123` | SUPERVISOR |
| `operator` | `operator123` | WAREHOUSE |

> บัญชีเหล่านี้สร้างเฉพาะเมื่อ SEED_DEMO=true รหัสผ่านใช้ bcrypt แล้ว ห้ามนำฐานข้อมูลเดโมไปใช้จริง ให้สร้างฐานข้อมูลใหม่และสร้าง Admin ผ่านคำสั่ง create-admin ตามขั้นตอน Production ด้านล่าง

## Run on Windows / VS Code

### 1) Start PostgreSQL

```bash
docker compose up -d
```

### 2) Download Go packages

```bash
go mod tidy
```

### 3) Run

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
$env:SEED_DEMO = 'true' # เฉพาะฐานข้อมูลเดโม
go run ./cmd/server
```

แอปโหลดค่าใน `.env` ให้อัตโนมัติ หากมีไฟล์นี้อยู่แล้วไม่ต้องคัดลอกซ้ำ ตัวแปรที่ตั้งไว้ใน terminal จะมีความสำคัญกว่าค่าใน `.env`

เปิด:

```text
http://localhost:8080
```

Default DB:

```text
DB_HOST=localhost
DB_PORT=5432
DB_NAME=easywms
DB_USER=easywms
DB_PASSWORD=easywms123
DB_SSLMODE=disable
JWT_SECRET=easywms-demo-secret-change-me
```

### Reset Demo Database

ถ้าเคยรัน V1/V2 ด้วย volume เดิม และต้องการ Demo Data ใหม่ทั้งหมด:

```bash
docker compose down -v
docker compose up -d
go run ./cmd/server
```

> `docker compose down -v` จะลบข้อมูล Demo PostgreSQL เดิมทั้งหมด

## Demo Flow แนะนำ

### Flow 1 — Receive + Lot

Login `operator` แล้ว Receive:

```text
SKU       RM-STEEL-001
Location  A-01-01
Qty       10
Lot       LOT-260914
Reference GR-DEMO-001
Reason    RCV
```

ใส่ MFG/EXP ได้ แล้วดูผลที่ `Inventory`, `Lot / Expiry`, `Movements`

### Flow 2 — Stock Count + Approval

1. Login `operator`
2. ไป `Stock Count`
3. นับยอดจริงให้ต่างจาก System Qty
4. ระบบสร้าง Adjustment = `PENDING`
5. Inventory **ยังไม่เปลี่ยน**
6. Logout แล้ว Login `supervisor`
7. ไป `Adjustment Approval`
8. กด Approve
9. Inventory เปลี่ยน และเกิด `ADJUST_IN` หรือ `ADJUST_OUT` ใน Movement

จุดนี้เหมาะสำหรับ Demo เรื่อง Audit / Internal Control ให้โรงงาน

### Flow 3 — Manual Adjustment

Operator สามารถสร้าง Adjustment Request เช่น:

```text
Direction   OUT
Qty         2
Reason      DMG
Note        Damaged during handling
```

จากนั้น Supervisor/Admin เป็นผู้ Approve/Reject

### Flow 4 — Product CSV

ใน `Master Data > Product`:

- Export CSV
- แก้ไฟล์ CSV
- Import กลับเข้าระบบ

Header ที่รองรับ:

```text
sku,name,barcode,unit,category_code,storage_type,min_stock
```

### Flow 5 — Label

ใน `Product Master` กด `Print` เพื่อเปิด Product Label สำหรับพิมพ์

## Main APIs

Public:

```text
POST /api/login
```

Authenticated:

```text
GET  /api/dashboard
GET  /api/inventory
GET  /api/inventory-lots
GET  /api/movements
GET  /api/stock-counts
GET  /api/adjustments
POST /api/receive
POST /api/issue
POST /api/transfer
POST /api/stock-count
POST /api/adjustments
POST /api/adjustments/:id/approve
POST /api/adjustments/:id/reject
```

Product:

```text
GET  /api/products
POST /api/products
GET  /api/products/export
POST /api/products/import
GET  /api/products/:sku/label
```

## Important Demo Notes

- Camera scanner ต้องได้รับสิทธิ์กล้องจาก Browser
- Browser บางรุ่นไม่มี `BarcodeDetector`; สามารถใช้ USB/Bluetooth scanner ที่ยิงค่าเข้า input ได้เหมือน Keyboard
- Product CSV ใช้ CSV เพื่อให้ Demo V3 ไม่ต้องเพิ่ม library Excel ภายนอกอีกตัว ถ้าจะใช้จริงสามารถเปลี่ยนเป็น `.xlsx` ด้วย `excelize`
- V3 เป็น sales/demo prototype ยังไม่ควรเปิด Public Internet โดยไม่เพิ่ม Production security, validation, backup, observability และ HTTPS

## จำนวนสินค้า

รับ เบิก ย้าย ปรับสต็อก และอัตราแปลงหน่วยรับใช้จำนวนเต็มตั้งแต่ 1 ขึ้นไป ยอดตรวจนับและสต็อกขั้นต่ำใช้จำนวนเต็มตั้งแต่ 0 ขึ้นไป กฎนี้รวมถึงการนำเข้า CSV และ API หากมีรายการทศนิยมให้แก้จำนวนก่อนบันทึก ระบบไม่ปัดเศษให้

## การปรับยอดและตรวจนับตาม Lot

รับเพิ่มและโอนเข้า Location ที่มีสต็อกได้ โดยปลายทางการโอนต้องต่างจากต้นทาง ตารางข้อมูลหลักแสดงค่าที่บันทึกเป็นข้อความเท่านั้น และ API ตรวจช่องบังคับ, Min Stock ตั้งแต่ศูนย์ และคลังที่ Zone อ้างถึง ผู้ดูแลไม่สามารถลบบัญชีตัวเองหรือ Admin ที่ยังใช้งานได้คนสุดท้าย

Product Label สร้างภาพ **Code 128** จาก Barcode หรือใช้ SKU เมื่อ Barcode ว่าง รองรับอักษรอังกฤษ ตัวเลข และสัญลักษณ์ ASCII ที่พิมพ์ได้ 1–80 ตัว หาก SKU เป็นภาษาไทยให้กำหนด Barcode แยก เปิด pop-up เพื่อพิมพ์ และทดสอบขนาดกระดาษ/การอ่านกับเครื่องพิมพ์และสแกนเนอร์จริงก่อนใช้งาน

- หน้า Adjustment ระบุ Lot ที่มีอยู่ใน Location นั้น หรือเว้นว่างสำหรับสต็อกที่ไม่ผูก Lot ยอดจะเปลี่ยนเมื่ออนุมัติเท่านั้น
- หน้า Stock Count เลือก Lot เพื่อดูและนับยอดของ Lot นั้น รวมถึง Lot ที่ยอดเป็นศูนย์ หากนับยอดรวมแล้วมีส่วนต่างในสินค้าที่ผูก Lot ระบบจะให้เลือก Lot ก่อน
- การอนุมัติเปลี่ยนยอดรวม ยอด Lot สถานะ และ Movement ใน transaction เดียว เก็บวันผลิต/หมดอายุเดิม และปฏิเสธยอดไม่พอหรือยอดตรวจนับที่เปลี่ยนระหว่างรออนุมัติ
- Lot ใหม่ให้สร้างผ่าน Receive เพื่อบันทึกวันผลิต/หมดอายุ ไม่สร้าง Lot ใหม่ผ่าน Adjustment
- CSV import จำกัด 5 MiB / 10,000 สินค้า ต้องมี sku และ name; SKU ซ้ำในไฟล์หรือ min_stock ไม่ถูกต้องจะถูกปฏิเสธทั้งไฟล์ และ DB error จะ rollback ทั้งหมด

## ตั้งค่า Production

1. เตรียม PostgreSQL ฐานข้อมูลใหม่และบัญชีเฉพาะระบบ ไม่ใช้ฐานข้อมูลหรือบัญชีเดโม ใช้ `docker-compose.yml` ที่มีให้เฉพาะงานพัฒนา
2. คัดลอก `.env.production.example` เป็น `.env.production` กรอก DB_PASSWORD และ JWT_SECRET แบบสุ่มอย่างน้อย 32 ตัวอักษร เก็บไฟล์นี้นอก Git และจำกัดสิทธิ์อ่าน หาก DB อยู่เครื่องอื่นต้องใช้ `DB_SSLMODE=verify-full` พร้อม trusted certificate
3. โหลด environment และสร้าง Admin คนแรก (คำสั่งจะปฏิเสธเมื่อมีบัญชีใดอยู่แล้ว):

```powershell
. ./scripts/Load-Env.ps1 .env.production
$env:ADMIN_USERNAME = 'warehouse-admin'
$credential = Get-Credential -UserName $env:ADMIN_USERNAME -Message 'Set first administrator password (12-72 bytes)'
$env:ADMIN_PASSWORD = $credential.GetNetworkCredential().Password
go run ./cmd/create-admin
Remove-Item Env:ADMIN_PASSWORD
go build -o easywms.exe ./cmd/server
./easywms.exe
```

4. ตั้ง Windows service/service manager ให้รันจาก root ของโปรเจกต์ พร้อม environment นี้และโฟลเดอร์ `web` ตั้ง restart-on-failure และเก็บ stdout/stderr ลงระบบ log
5. ให้ reverse proxy บนเครื่องเดียวกันรับ HTTPS และส่งต่อไป `127.0.0.1:8080` แอป bind loopback เป็นค่าเริ่มต้น ใช้ `APP_HOST` เมื่อจำเป็นต้องเปลี่ยน อย่าเปิด HTTP ของแอปตรงสู่อินเทอร์เน็ต
6. ตรวจ `/healthz` (process) และ `/readyz` (DB ping timeout 2 วินาที; DB ล่มตอบ 503) จากระบบ monitoring ทุก 30 วินาที และตั้งแจ้งเตือนเมื่อไม่พร้อมต่อเนื่อง

แอปบังคับ APP_ENV เป็น production/development/test และ production ปฏิเสธ secret/password เดโมกับ SEED_DEMO=true แต่ไม่ลบบัญชีเดโมที่มีอยู่ในฐานข้อมูลเดิมให้โดยอัตโนมัติ

Login จำกัด 10 ครั้ง/นาทีต่อ IP ต่อ process และตอบ 429 พร้อม Retry-After ไม่เชื่อ X-Forwarded-For โดยอัตโนมัติ เมื่ออยู่หลัง proxy ผู้ใช้จะถูกนับรวมตาม IP ของ proxy ให้ตั้งข้อจำกัด login ที่ gateway ด้วย โดยเฉพาะหลาย instance; อย่าเปิด trusted proxies ให้ทุก IP

ก่อนอัปเกรดให้สำรองข้อมูลและทดลองบนฐานข้อมูลที่กู้คืนแยกไว้ แอปยังใช้ GORM AutoMigrate ตอนเริ่ม รวมถึงคอลัมน์ lot_no ใน adjustments/stock_counts ให้หยุด instance เก่าก่อนอัปเกรด และเก็บ binary รุ่นเดิมพร้อม backup สำหรับ rollback ไม่ควร downgrade schema บนข้อมูลจริงโดยตรง

## สำรองและทดลองกู้คืน

ติดตั้ง PostgreSQL client tools รุ่นเดียวกับ server หรือรุ่นที่รองรับ และตั้ง `PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER` กับ `PGPASSFILE` สำหรับรหัสผ่าน (ตัวแปรชุดนี้แยกจาก DB_* ของแอป)

```powershell
$env:PGHOST = 'localhost'
$env:PGPORT = '5432'
$env:PGDATABASE = 'easywms'
$env:PGUSER = 'easywms'
$env:PGPASSFILE = 'C:\secure\pgpass.conf'
./scripts/Backup.ps1
# สร้างฐานข้อมูลว่างแยกสำหรับทดลอง ห้ามใช้ฐานข้อมูลจริงเป็นปลายทาง
createdb --no-password easywms_restore_trial
./scripts/Restore-Test.ps1 -Archive ./backups/<backup-file>.dump -TargetDatabase easywms_restore_trial
```

Backup ใช้ custom archive พร้อม SHA256; Restore ตรวจ checksum ปฏิเสธ target ที่ไม่ว่าง และใช้ transaction โดยไม่ drop/clean ตาราง ต้องเปรียบเทียบจำนวนแถวและทดลองรับ–จ่าย–โอน–นับ–อนุมัติบนข้อมูลที่กู้คืนด้วย จึงจะถือว่าซ้อมกู้คืนผ่าน

ตั้ง Task Scheduler ให้สำรองทุกวันด้วย service account ที่มีสิทธิ์เหมาะสม ส่งสำเนาเข้ารหัสไปอีกเครื่อง/ที่เก็บข้อมูล และกำหนดระยะเก็บตามข้อตกลงลูกค้า สคริปต์ไม่ลบ backup เก่า ไม่ติดตั้ง schedule และไม่ส่งข้อมูลออกนอกเครื่องโดยอัตโนมัติ

## ทดสอบก่อนส่งมอบ

```powershell
./scripts/Test.ps1
# Integration ต้องใช้ฐานข้อมูลทดสอบแยกเท่านั้น (สร้าง/ลบ schema ชั่วคราว)
$env:TEST_DATABASE_DSN = 'host=localhost port=5433 user=easywms_test password=integration_only dbname=easywms_test sslmode=disable'
./scripts/Test.ps1 -Integration
```

`Test.ps1` ใช้ Go cache ใต้ TEMP เพื่อหลีกเลี่ยงปัญหาสิทธิ์ cache เดิม ตรวจ Go tests, go vet, JavaScript syntax และ Lot UI tests เมื่อมี Node หากไม่ตั้ง TEST_DATABASE_DSN การทดสอบฐานข้อมูลจะถูกข้าม; `-Integration` จะปฏิเสธการรันที่ไม่มี DSN

`.github/workflows/test.yml` เตรียม PostgreSQL 16 แยกและรัน integration tests พร้อม race detector เมื่อ push/เปิด PR แต่ยังต้องตรวจว่า CI ผ่านจริงก่อนส่งมอบ รวมทั้งทดสอบหน้าจอจริง อุปกรณ์สแกน โหลดตามจำนวนผู้ใช้เป้าหมาย และซ้อมกู้คืนใน environment ลูกค้า
