const{test,after}=require('node:test');const assert=require('node:assert/strict');
const Transaction=require('../../build/src/helpers/transaction').default;
const{rawQuery}=require('../../build/src/helpers/stores-helpers');
const{up}=require('../../build/src/db/migrations/migration_files/20261117000000_create_spot_market_projections');
const{projectSpotMarketBlock,projectSpotTrade}=require('../../build/src/stores/spot-market-projection-store');
const{readSpotMarket}=require('../../build/src/stores/spot-market-read-store');
const{marketChanges}=require('../../build/src/stores/spot-market-notification-store');
const{knexPrimary}=require('../../build/src/helpers/knex');
after(async()=>{await knexPrimary.destroy();});
const eid=(i)=>{const b=Buffer.alloc(12);b.writeUInt32BE(i,8);return b;};
async function fixture(run){
 const txId=await Transaction.start(),tx=Transaction.get(txId);try{
  const q=(sql,bindings=[])=>rawQuery(sql,{txId,bindings});
  await q('CREATE TEMP TABLE blocks ("blockHeight" bigint PRIMARY KEY,time timestamptz) ON COMMIT DROP');
  await q('CREATE TEMP TABLE tendermint_events (id bytea PRIMARY KEY,"blockHeight" bigint) ON COMMIT DROP');
  await q('CREATE TEMP TABLE spot_fills ("eventId" bytea PRIMARY KEY,"makerOrder" jsonb,"takerOrder" jsonb,"baseAssetId" bigint,"quoteAssetId" bigint,"baseQuantums" numeric(78,0),"quoteQuantums" numeric(78,0),"makerFeeQuoteQuantums" numeric(78,0),"takerFeeQuoteQuantums" numeric(78,0)) ON COMMIT DROP');
  await q('CREATE TEMP TABLE indexer_sync_state (id int PRIMARY KEY,"chainId" text,"projectedHeight" bigint,reason text) ON COMMIT DROP');
  await q('CREATE TEMP TABLE spot_markets ("clobPairId" bigint,"baseAssetId" bigint,"quoteAssetId" bigint) ON COMMIT DROP');
  await up({get schema(){return tx.schema.withSchema('pg_temp');},fn:tx.fn});
  await q("INSERT INTO blocks VALUES (1,'2026-11-17T00:00:10Z')");
  await q("INSERT INTO indexer_sync_state VALUES (1,'t05-fixture',1,'caught_up')");
  await q('INSERT INTO spot_markets VALUES(100,1,0)');
  const fill=async(i,base='2',quote='20')=>{
   await q('INSERT INTO tendermint_events VALUES (?,1)',[eid(i)]);
   await q('INSERT INTO spot_fills VALUES (?,?,?,?,?,?,?,?,?)',[eid(i),JSON.stringify({clobPairId:'100'}),JSON.stringify({clobPairId:'100'}),'1','0',base,quote,'1','2']);
  };
  await run({q,txId,fill});
 }finally{await Transaction.rollback(txId);}
}
test('M05/M07/M08 real SQL duplicate replay preserves one trade and seven exact bars',()=>fixture(async({q,txId,fill})=>{
 await fill(1,'9007199254740993','18014398509481987');await projectSpotMarketBlock(txId,'1');await projectSpotMarketBlock(txId,'1');
 assert.equal((await q('SELECT count(*)::text AS n FROM spot_public_trades')).rows[0].n,'1');
 const bars=(await q('SELECT * FROM spot_candles')).rows;assert.equal(bars.length,7);assert.equal(bars[0].body.baseQuantums,'9007199254740993');
 assert.equal((await q('SELECT count(*)::text AS n FROM spot_market_changes')).rows[0].n,'8');
}));
test('M19 SQL failure rolls back trade, bars and notifications together',()=>fixture(async({q,txId,fill})=>{
 await fill(1);await q('SAVEPOINT failure');
 await q("ALTER TABLE spot_candles ADD CONSTRAINT deny_bar CHECK (resolution <> '1DAY')");
 await assert.rejects(projectSpotMarketBlock(txId,'1'));await q('ROLLBACK TO SAVEPOINT failure');
 assert.equal((await q('SELECT count(*)::text AS n FROM spot_public_trades')).rows[0].n,'0');
 assert.equal((await q('SELECT count(*)::text AS n FROM spot_market_changes')).rows[0].n,'0');
 await projectSpotMarketBlock(txId,'1');assert.equal((await q('SELECT count(*)::text AS n FROM spot_public_trades')).rows[0].n,'1');
}));
test('M17 rejects conflicting repeated identity without changing prior amounts',()=>fixture(async({q,txId,fill})=>{
 await fill(1);await projectSpotMarketBlock(txId,'1');
 const row=(await q('SELECT f.*,e."blockHeight",b.time AS "blockTime" FROM spot_fills f JOIN tendermint_events e ON e.id=f."eventId" JOIN blocks b ON b."blockHeight"=e."blockHeight"')).rows[0];
 await assert.rejects(projectSpotTrade(txId,{...row,quoteQuantums:'21'}),/EVENT_CONFLICT/);
 assert.equal((await q('SELECT "quoteQuantums" FROM spot_public_trades')).rows[0].quoteQuantums,'20');
}));

test('M18 a late older source fill repairs open without replacing the later close',()=>fixture(async({q,txId,fill})=>{
 await fill(1,'2','20');await q("INSERT INTO blocks VALUES(2,'2026-11-17T00:00:20Z')");await q('INSERT INTO tendermint_events VALUES (?,2)',[eid(2)]);await q('INSERT INTO spot_fills VALUES (?,?,?,?,?,?,?,?,?)',[eid(2),JSON.stringify({clobPairId:'100'}),JSON.stringify({clobPairId:'100'}),'1','0','3','60','1','2']);await projectSpotMarketBlock(txId,'2');await projectSpotMarketBlock(txId,'1');const bar=(await q("SELECT body FROM spot_candles WHERE resolution='1MIN'")).rows[0].body;assert.deepEqual(bar.open,{numerator:'20',denominator:'2'});assert.deepEqual(bar.close,{numerator:'60',denominator:'3'});assert.deepEqual(bar.high,bar.close);assert.deepEqual(bar.low,bar.open);assert.equal(bar.baseQuantums,'5');assert.equal(bar.quoteQuantums,'80');
}));
