const{test,before,after}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),os=require('node:os'),path=require('node:path'),crypto=require('node:crypto');
const pg=require('../../build/src/index'),{knexPrimary}=require('../../build/src/helpers/knex'),{up}=require('../../build/src/db/migrations/migration_files/20261117000000_create_spot_market_projections');
const schema=process.env.NAXA_T05_CONTRACT_SCHEMA,chain='t05-contract',market='100';assert(/^naxa_t05_contract_[a-z0-9_]+$/.test(schema||''));
const q=async(sql,bindings=[])=> (await pg.storeHelpers.rawQuery(sql,{bindings})).rows;
let temp,functionsBefore;
const functionHash=async()=> (await q("SELECT md5(coalesce(string_agg(oid::text,',' ORDER BY oid),'')) AS hash FROM pg_proc WHERE pronamespace='public'::regnamespace AND proname LIKE 'dydx_%'"))[0].hash;
const eid=i=>{const b=Buffer.alloc(12);b.writeUInt32BE(i,0);b.writeUInt32BE(2,4);return b;};
async function add(i,quote){const at=['','2026-11-17T00:00:10Z','2026-11-17T00:02:10Z','2026-11-17T00:03:10Z','2026-11-17T00:03:20Z'][i];await q('INSERT INTO blocks VALUES (?,?)',[String(i),at]);await q('INSERT INTO tendermint_events VALUES (?,?)',[eid(i),String(i)]);await q('INSERT INTO spot_fills VALUES (?,?,?,?,?,?,?,?,?)',[eid(i),JSON.stringify({clobPairId:'100'}),JSON.stringify({clobPairId:'100'}),'2','0','2',quote,'1','2']);}
before(async()=>{
 functionsBefore=await functionHash();assert.equal((await q('SELECT count(*)::text AS n FROM pg_namespace WHERE nspname=?',[schema]))[0].n,'0');await q('CREATE SCHEMA ??',[schema]);assert.equal((await q('SELECT current_schema() AS name'))[0].name,schema);
 await q('CREATE TABLE blocks ("blockHeight" bigint PRIMARY KEY,time timestamptz)');await q('CREATE TABLE tendermint_events (id bytea PRIMARY KEY,"blockHeight" bigint)');
 await q('CREATE TABLE spot_fills ("eventId" bytea PRIMARY KEY,"makerOrder" jsonb,"takerOrder" jsonb,"baseAssetId" bigint,"quoteAssetId" bigint,"baseQuantums" numeric(78,0),"quoteQuantums" numeric(78,0),"makerFeeQuoteQuantums" numeric(78,0),"takerFeeQuoteQuantums" numeric(78,0))');
 await q('CREATE TABLE indexer_sync_state(id int PRIMARY KEY,"chainId" text,"projectedHeight" bigint,reason text)');await q('CREATE TABLE spot_markets("clobPairId" bigint,"baseAssetId" bigint,"quoteAssetId" bigint)');
 await up(knexPrimary);await q("INSERT INTO indexer_sync_state VALUES(1,'t05-contract',3,'caught_up')");
 temp=fs.mkdtempSync(path.join(os.tmpdir(),'naxa-t05-contract-'));const file=path.join(temp,'genesis.json'),bytes=JSON.stringify({chain_id:chain,initial_height:'1',app_state:{clob:{clob_pairs:[{id:100,spot_clob_metadata:{base_asset_id:2,quote_asset_id:0}}]},assets:{assets:[{id:2,atomic_resolution:-8},{id:0,atomic_resolution:-6}]}}});fs.writeFileSync(file,bytes);process.env.NAXA_SPOT_GENESIS_FILE=file;process.env.NAXA_SPOT_GENESIS_SHA256=crypto.createHash('sha256').update(bytes).digest('hex');process.env.NAXA_SPOT_PUBLISHER_ID='contract-node';
 await add(1,'20');await add(2,'20');await add(3,'30');
});
after(async()=>{try{assert.equal(await functionHash(),functionsBefore,'public SQL functions must not be removed');}finally{await pg.SpotMarketConnections.close();if(temp)fs.rmSync(temp,{recursive:true});}});
test('M13 real read resolver uses verified genesis when projected market table is empty',async()=>{assert.equal((await q('SELECT count(*)::text AS n FROM spot_markets'))[0].n,'0');assert.equal((await pg.SpotMarketCatalog.resolveSpotMarket(chain,market)).source,'verified_genesis');});
test('M17 dry run, bounded batches, live tail and idempotent completion',async()=>{
 const dry=await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(chain,false,1);assert.equal(dry.rows,'1');assert.equal((await q('SELECT count(*)::text AS n FROM spot_public_trades'))[0].n,'0');
 let r=await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(chain,true,1);assert.equal(r.complete,false);await assert.rejects(pg.SpotMarketReadStore.readSpotMarket('trades',{chainId:chain,clobPairId:market}),/PROJECTION_REBUILDING/);
 await add(4,'40');await q('UPDATE indexer_sync_state SET "projectedHeight"=4');const tx=await pg.Transaction.start();try{await pg.SpotMarketProjectionStore.projectSpotMarketBlock(tx,'4');await pg.Transaction.commit(tx);}catch(e){await pg.Transaction.rollback(tx);throw e;}
 const batches=[];for(let i=0;i<10;i++){r=await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(chain,true,1);batches.push(r);if(r.complete)break;}assert.equal(r.complete,true);assert.equal((await q('SELECT count(*)::text AS n FROM spot_public_trades'))[0].n,'4');
 const day=(await q("SELECT body FROM spot_candles WHERE resolution='1DAY'"))[0].body;assert.equal(day.baseQuantums,'8');assert.equal(day.quoteQuantums,'110');const before=(await q('SELECT count(*)::text AS n FROM spot_market_changes'))[0].n;await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(chain,true,1);assert.equal((await q('SELECT count(*)::text AS n FROM spot_market_changes'))[0].n,before);
 console.log('BACKFILL_BATCHES',JSON.stringify(batches));
});
test('M05 bounded recent-first public tape and old-page cursor preserve exact strings',async()=>{
 const first=await pg.SpotMarketReadStore.readSpotMarket('trades',{chainId:chain,clobPairId:market,limit:'2'});assert.equal(first.order,'desc');assert.equal(first.data[0].eventId,eid(4).toString('hex'));assert.equal(first.data[0].quoteQuantums,'40');const next=await pg.SpotMarketReadStore.readSpotMarket('trades',{chainId:chain,clobPairId:market,limit:'2',cursor:first.nextCursor});assert.deepEqual([...first.data,...next.data].map(x=>x.eventId),[4,3,2,1].map(i=>eid(i).toString('hex')));assert.equal(next.nextCursor,null);assert.equal(first.unavailable.bankBalance,true);
});
test('M11/M18 read gaps are synthetic only, exact and never extend into the future',async()=>{
 const view=await pg.SpotMarketReadStore.readSpotMarket('candles',{chainId:chain,clobPairId:market,resolution:'1MIN',start:'2026-11-17T00:00:00Z',end:'2026-11-17T00:04:00Z'});assert.equal(view.data.length,4);assert.equal(view.data[1].synthetic,true);assert.equal(view.data[1].baseQuantums,'0');assert.equal((await q("SELECT count(*)::text AS n FROM spot_candles WHERE resolution='1MIN'"))[0].n,'3');assert.equal(view.data[3].high.numerator,'40');assert.equal(view.data[3].low.numerator,'30');
 await assert.rejects(pg.SpotMarketReadStore.readSpotMarket('candles',{chainId:chain,clobPairId:market,resolution:'1MIN',start:'2026-11-17T00:03:00Z',end:'2026-11-17T00:05:00Z'}),/INVALID_QUERY/);
});
test('M14/M20 watermark lag and stale or absent node book stay unavailable',async()=>{
 await q("UPDATE indexer_sync_state SET reason='gap'");await assert.rejects(pg.SpotMarketReadStore.readSpotMarket('trades',{chainId:chain,clobPairId:market}),/PROJECTION_SYNCING/);await q("UPDATE indexer_sync_state SET reason='caught_up'");
 const scope={chainId:chain,clobPairId:market};await assert.rejects(pg.SpotMarketReadStore.readSpotMarket('orderbook',scope,async()=>null),/BOOK_SYNCING/);
 const state={status:'ready',orders:{},sequence:'1',sourceEpoch:'epoch',snapshotId:'snap',committedHeight:'4',seenAt:Date.now()-16000};await assert.rejects(pg.SpotMarketReadStore.readSpotMarket('orderbook',scope,async()=>JSON.stringify(state)),/BOOK_STALE/);
});
test('M19 notification cursors tolerate other-market holes and explicitly report retention loss',async()=>{
 const view=await pg.SpotMarketReadStore.readSpotMarket('trades',{chainId:chain,clobPairId:market});const cursor=view.changeCursor;await q("INSERT INTO spot_market_changes (\"clobPairId\",kind,object,\"blockHeight\") SELECT 101,'trade','{}',4 FROM generate_series(1,10)");
 await q('INSERT INTO spot_market_changes ("clobPairId",kind,object,"blockHeight") VALUES(100,?,?,4)',['trade',JSON.stringify({eventId:'retained'})]);const page=await pg.SpotMarketNotificationStore.marketChanges(chain,market,cursor);assert.equal(page.expired,false);assert.equal(page.rows.length,1);
 await q('UPDATE spot_market_changes SET "createdAt"=now()-interval \'25 hours\' WHERE "clobPairId"=100 AND "changeId"<=?',[cursor]);const tx=await pg.Transaction.start();try{await pg.SpotMarketNotificationStore.trimMarketChanges(tx);await pg.Transaction.commit(tx);}catch(e){await pg.Transaction.rollback(tx);throw e;}
 assert.equal((await pg.SpotMarketNotificationStore.marketChanges(chain,market,'1')).expired,true);assert.equal((await pg.SpotMarketNotificationStore.marketChanges(chain,market,cursor)).expired,false);
});
