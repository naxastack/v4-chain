const{test}=require('node:test');const assert=require('node:assert/strict');const{createHash}=require('node:crypto');
const{SpotBook}=require('../../build/src/lib/spot-orderbook');const identity={chainId:'test',publisherId:'node1',clobPairId:'100'};
const order={id:'alice/2/1/0/100',side:'1',quantums:'9007199254740993',subticks:'10',totalFilled:'0',goodTilBlock:'20',goodTilBlockTime:'0'};
function data(seq,kind,extra={}){return{...identity,version:'1',sourceEpoch:'epoch1',sequence:String(seq),kind,committedHeight:'10',blockTime:'2026-11-17T00:00:00Z',...extra};}
function install(book,orders=[order],epoch='epoch1'){
 const raws=orders.map(o=>Buffer.from(JSON.stringify(o)));const hash=createHash('sha256');for(const raw of raws){const size=Buffer.alloc(4);size.writeUInt32BE(raw.length);hash.update(size).update(raw);}
 const meta={sourceEpoch:epoch,snapshotId:'snap',count:String(orders.length),digest:hash.digest('hex')};
 book.ingest(data(1,'snapshot_begin',meta));orders.forEach((o,i)=>book.ingest(data(i+2,'snapshot_order',{...meta,raw:raws[i],update:{kind:'place',order:o}})));
 book.ingest(data(orders.length+2,'snapshot_end',meta));return orders.length+2;
}
test('M01/M04/M15 atomic snapshot uses complete order identity, not SQL plus stream',()=>{const b=new SpotBook(identity);install(b,[order,{...order,id:'bob/2/1/64/100'}]);const s=b.snapshot();assert.equal(s.bids[0].quantums,'18014398509481986');assert.equal(s.status,'ready');});
test('M14 missing sequence never exposes stale depth; next full snapshot repairs',()=>{const b=new SpotBook(identity);install(b);b.ingest(data(5,'heartbeat'));assert.throws(()=>b.snapshot(),/SYNCING/);install(b,[order],'epoch2');assert.equal(b.snapshot().bids.length,1);});
test('M03 expire GTB even with missing cancel message',()=>{const b=new SpotBook(identity);const seq=install(b);b.ingest(data(seq+1,'heartbeat',{committedHeight:'21'}));assert.equal(b.snapshot().bids.length,0);});
test('M02 cumulative fill and duplicate updates never subtract twice',()=>{const b=new SpotBook(identity);const n=install(b);const delta=data(n+1,'delta',{update:{kind:'update',id:order.id,totalFilled:'2'},raw:Buffer.from('fill')});b.ingest(delta);b.ingest(delta);assert.equal(b.snapshot().bids[0].quantums,'9007199254740991');});
test('M16 incomplete or mismatched snapshot stays unavailable',()=>{const b=new SpotBook(identity);b.ingest(data(1,'snapshot_begin',{snapshotId:'s',count:'1',digest:'ab'.repeat(32)}));b.ingest(data(2,'snapshot_end',{snapshotId:'s',count:'1',digest:'ab'.repeat(32)}));assert.throws(()=>b.snapshot(),/SYNCING/);});
test('M14 heartbeat timeout invalidates a formerly ready book',()=>{const b=new SpotBook(identity);install(b);assert.throws(()=>b.snapshot(Date.now()+16000),/STALE/);});
test('M20 untrusted identity is rejected',()=>{const b=new SpotBook(identity);assert.throws(()=>b.ingest(data(1,'heartbeat',{publisherId:'wrong'})),/SOURCE/);});
