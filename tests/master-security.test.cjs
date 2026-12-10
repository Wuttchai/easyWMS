const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function context(){let click;const container={addEventListener:(event,fn)=>click=fn,contains:()=>true};const ctx=vm.createContext({document:{querySelectorAll:()=>[]},$:()=>container,esc,fmt:String});vm.runInContext(fs.readFileSync('web/js/master.js','utf8'),ctx);return {ctx,click};}
test('all stored master values are escaped even when they begin with button markup',()=>{
 const {ctx}=context();ctx.payload='<button onclick="window.compromised=true">Run</button>';
 const actual=vm.runInContext('masterCell(payload)',ctx);
 assert.equal(actual,esc(ctx.payload));assert.ok(!actual.includes('<button'));
});
test('print/delete data cannot escape HTML attributes or become inline JavaScript',()=>{
 const {ctx,click}=context();ctx.sku=`x');window.compromised=true;//" autofocus onfocus="alert(1)`;
 const print=vm.runInContext("masterCell({action:'print',sku})",ctx);
 assert.ok(print.includes('data-sku="'+esc(ctx.sku)+'"'));assert.ok(!print.includes('onclick='));
 const del=vm.runInContext("masterCell(masterDeleteButton({id:'id',sku}))",ctx);
 assert.ok(del.includes('data-label="'+esc(ctx.sku)+'"'));assert.ok(!del.includes('onclick='));
 let received;ctx.printLabel=value=>received=value;
 click({target:{closest:()=>({dataset:{masterAction:'print',sku:ctx.sku}})}});
 assert.equal(received,ctx.sku);
});
