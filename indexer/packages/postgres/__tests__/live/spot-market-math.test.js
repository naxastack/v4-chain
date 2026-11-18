const {test}=require('node:test');
const assert=require('node:assert/strict');
const {buildCandles,gapFill}=require('../../build/src/lib/spot-market-math');
const trade=(eventId,base,quote,time='2026-11-17T00:00:10Z')=>({eventId,baseQuantums:base,quoteQuantums:quote,blockTime:time});
test('M18 exact rational OHLC and volumes above 2^53',()=>{
 const bars=buildCandles([trade('02','9007199254740993','18014398509481987'),trade('01','9007199254740993','18014398509481986')],'1MIN');
 assert.equal(bars.length,1);const b=bars[0];assert.deepEqual(b.open,{numerator:'18014398509481986',denominator:'9007199254740993'});
 assert.deepEqual(b.high,b.close);assert.equal(b.baseQuantums,'18014398509481986');assert.equal(b.quoteQuantums,'36028797018963973');
});
test('M07 duplicate identity never doubles volume and conflict rejects',()=>{
 const t=trade('01','2','20');assert.equal(buildCandles([t,t],'1MIN')[0].baseQuantums,'2');
 assert.throws(()=>buildCandles([t,{...t,quoteQuantums:'21'}],'1MIN'),/EVENT_CONFLICT/);
});
test('M06 zero base is excluded and invalid quantities reject',()=>{
 assert.equal(buildCandles([trade('01','0','0')],'1MIN').length,0);
 assert.throws(()=>buildCandles([trade('01','-1','2')],'1MIN'),/INTEGER/);
 assert.throws(()=>buildCandles([trade('01','01','2')],'1MIN'),/INTEGER/);
});
test('M11 gap fill uses prior close without inserting prehistory',()=>{
 const bars=buildCandles([trade('01','2','20'),trade('02','1','30','2026-11-17T00:02:00Z')],'1MIN');
 const result=gapFill(bars,'1MIN','2026-11-17T00:00:00Z','2026-11-17T00:03:00Z');
 assert.equal(result.length,3);assert.equal(result[1].synthetic,true);assert.equal(result[1].baseQuantums,'0');assert.deepEqual(result[1].close,result[0].close);assert.equal(bars.length,2);
 assert.equal(gapFill(bars,'1MIN','2026-11-16T23:59:00Z','2026-11-17T00:01:00Z').length,1);
});
test('M18 exact end boundary and seven resolutions',()=>{
 for(const res of ['1MIN','5MINS','15MINS','30MINS','1HOUR','4HOURS','1DAY'])assert.equal(buildCandles([trade('01','1','2')],res).length,1);
 assert.throws(()=>buildCandles([], '2MIN'),/RESOLUTION/);
});
test('M20 bounded ranges reject before allocating gaps',()=>{
 assert.throws(()=>gapFill([],'1MIN','2026-11-17T00:00:00Z','2026-11-18T00:00:00Z'),/QUERY_LIMIT/);
});
