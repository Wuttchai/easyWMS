const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const ctx=vm.createContext({});
vm.runInContext(fs.readFileSync('web/js/business.js','utf8'),ctx);

test('movement thresholds use inclusive lower bounds and never classify missing history as idle',()=>{
  const status=days=>ctx.activityStatus(days,30,90);
  assert.equal(status(29),'ปกติ');
  assert.equal(status(30),'เคลื่อนไหวช้า');
  assert.equal(status(89),'เคลื่อนไหวช้า');
  assert.equal(status(90),'ไม่เคลื่อนไหว');
  assert.equal(status(null),'ไม่มีประวัติ');
  assert.equal(ctx.activityStatus(60,10,60),'ไม่เคลื่อนไหว');
});

test('menu visibility follows server grants',()=>{
  ctx.me={role:'WAREHOUSE',menus:['reports']};
  assert.equal(ctx.hasMenu('reports'),true);
  assert.equal(ctx.hasMenu('issue'),false);
  ctx.me={role:'ADMIN'};
  assert.equal(ctx.hasMenu('master'),true);
});

test('onsite evidence templates have blank results and editable local copies',()=>{
  for(const [file,n] of [['03-UAT',17],['05-SITE',12]]){
    const raw=fs.readFileSync('docs/'+file+'.html','utf8');
    assert.equal(raw.split('>ยังไม่ทดสอบ</span>').length-1,n);
    assert.match(raw,/function saveCopy/);
    assert.doesNotMatch(raw,/\[\[|<script src=|fetch\(/);
  }
});
