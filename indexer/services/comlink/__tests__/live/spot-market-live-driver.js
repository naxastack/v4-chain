/* eslint-disable no-console, max-len, global-require, import/no-dynamic-require */
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto'),http=require('node:http');
const{spawn}=require('node:child_process');const{once}=require('node:events');
const pg=require('@dydxprotocol-indexer/postgres');const{knexPrimary}=require('@dydxprotocol-indexer/postgres/build/src/helpers/knex');
const ender=path.resolve(__dirname,'../../../ender'),socks=path.resolve(__dirname,'../../../socks'),bookRoot=path.resolve(__dirname,'../../../spot-orderbook');
const{Kafka}=require(require.resolve('kafkajs',{paths:[ender]})),WS=require(require.resolve('ws',{paths:[socks]}));
const E=process.env.NAXA_T05_ARTIFACTS,SCHEMA=process.env.NAXA_T05_SCHEMA;
assert(E&&path.isAbsolute(E));assert(/^naxa_t05_[a-z0-9_]+$/.test(SCHEMA||''));assert.equal(process.env.DB_NAME,'naxa_d8_t02_live');
const mode=process.argv[2],cfg=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3])):{};
const sql=async(q,bindings=[])=> (await pg.storeHelpers.rawQuery(q,{bindings})).rows;
const save=(name,value)=>fs.writeFileSync(path.join(E,name+'.json.txt'),JSON.stringify(value,null,2));
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
const broker=new Kafka({clientId:'naxa-t05-live',brokers:['127.0.0.1:9092'],logLevel:1});
async function admin(fn){const a=broker.admin();await a.connect();try{return await fn(a);}finally{await a.disconnect();}}
async function verifySchema(){assert.equal((await sql('SELECT current_schema() AS name'))[0].name,SCHEMA,'private test schema required');}
async function control(action){
 const driver=JSON.parse(fs.readFileSync(cfg.driverConfig)),ready=JSON.parse(fs.readFileSync(driver.ready));
 const response=await fetch(ready.http+'/t05/'+action,{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify(cfg),signal:AbortSignal.timeout(125000)});
 const result=await response.json();console.log(JSON.stringify(result));assert.equal(response.status,200);assert.equal(result.status,'PASS');
}
async function main(){
 if(mode==='checkpoint'||mode==='restart'){try{await control(mode);}finally{await pg.SpotMarketConnections.close();}return;}
 if(mode==='prepare'){
  assert.equal((await sql('SELECT count(*)::text AS n FROM pg_namespace WHERE nspname=?',[SCHEMA]))[0].n,'0','never reset an existing schema');
  await sql('CREATE SCHEMA ??',[SCHEMA]);await verifySchema();
  await knexPrimary.migrate.latest({loadExtensions:['.js'],schemaName:SCHEMA});
  const tables=await sql('SELECT table_name FROM information_schema.tables WHERE table_schema=?',[SCHEMA]);
  for(const name of ['blocks','tendermint_events','spot_fills','spot_public_trades','spot_candles','spot_market_projection_state'])assert(tables.some(x=>x.table_name===name),name);
  await admin(async a=>{await a.createTopics({waitForLeaders:true,topics:[{topic:'to-spot-orderbook',numPartitions:1,replicationFactor:1,configEntries:[{name:'cleanup.policy',value:'delete'},{name:'retention.ms',value:'86400000'}]}]});const meta=await a.fetchTopicMetadata({topics:['to-spot-orderbook']});assert.equal(meta.topics[0].partitions.length,1);save('28-kafka-start-offsets',await a.fetchTopicOffsets('to-ender'));});
  save('28-private-schema-prepared',{schema:SCHEMA,createdTables:String(tables.length),sourceDirectory:__dirname,noDatabaseCreated:true,noExistingDataCleared:true});
  await pg.SpotMarketConnections.close();console.log('PREPARE_EXIT=0');return;
 }
 if(mode==='purge'){console.log('T05 keeps all Kafka messages and existing database data');await pg.SpotMarketConnections.close();return;}
 assert.equal(mode,'consume');await verifySchema();await consume();
}
async function socketSnapshot(base,channel,query){
 return new Promise((resolve,reject)=>{const ws=new WS(base.replace('http:','ws:')),timer=setTimeout(()=>{ws.terminate();reject(Error('WS_TIMEOUT'));},8000);
 ws.on('open',()=>ws.send(JSON.stringify({type:'subscribe',channel,id:JSON.stringify(query)})));
 ws.on('message',raw=>{const m=JSON.parse(raw.toString());if(m.channel===channel&&m.type==='subscribed'){clearTimeout(timer);ws.close();resolve(m.contents);}});ws.on('error',e=>{clearTimeout(timer);reject(e);});
 });
}
function oracleCandles(trades,resolution){
 const widths={'1MIN':60000,'5MINS':300000,'15MINS':900000,'30MINS':1800000,'1HOUR':3600000,'4HOURS':14400000,'1DAY':86400000},width=widths[resolution],buckets=new Map();
 const price=t=>({numerator:t.quoteQuantums,denominator:t.baseQuantums});const cmp=(a,b)=>BigInt(a.numerator)*BigInt(b.denominator)-BigInt(b.numerator)*BigInt(a.denominator);
 for(const t of [...trades].sort((a,b)=>Date.parse(a.blockTime)-Date.parse(b.blockTime)||(a.eventId<b.eventId?-1:1))){
  const key=new Date(Math.floor(Date.parse(t.blockTime)/width)*width).toISOString(),p=price(t);
  if(!buckets.has(key))buckets.set(key,{startedAt:key,open:p,high:p,low:p,close:p,baseQuantums:'0',quoteQuantums:'0',synthetic:false});
  const b=buckets.get(key);if(cmp(p,b.high)>0n)b.high=p;if(cmp(p,b.low)<0n)b.low=p;b.close=p;b.baseQuantums=(BigInt(b.baseQuantums)+BigInt(t.baseQuantums)).toString();b.quoteQuantums=(BigInt(b.quoteQuantums)+BigInt(t.quoteQuantums)).toString();
 }
 return [...buckets.values()];
}
function rawTrades(records,height){
 const proto=require('@dydxprotocol-indexer/v4-protos'),rows=[];
 for(const record of records){if(BigInt(record.height)>BigInt(height))continue;const block=proto.IndexerTendermintBlock.decode(Buffer.from(record.payload,'base64'));
  for(const event of block.events){if(event.subtype!=='spot_fill')continue;const f=proto.SpotFillEventV1.decode(event.dataBytes);if(BigInt(f.baseQuantums)===0n)continue;
   rows.push({eventId:pg.TendermintEventTable.createEventId(String(block.height),require(path.join(ender,'build/src/lib/helper')).indexerTendermintEventToTransactionIndex(event),event.eventIndex).toString('hex'),clobPairId:String(f.makerOrder.clobPairId),blockHeight:String(block.height),blockTime:block.time.toISOString(),baseAssetId:String(f.baseAssetId),quoteAssetId:String(f.quoteAssetId),baseQuantums:f.baseQuantums,quoteQuantums:f.quoteQuantums,makerFeeQuoteQuantums:f.makerFeeQuoteQuantums,takerFeeQuoteQuantums:f.takerFeeQuoteQuantums});
  }
 }
 return rows.sort((a,b)=>a.eventId.localeCompare(b.eventId));
}

async function consume(){
 Object.assign(process.env,{INDEXER_CHAIN_ID:cfg.chain,INDEXER_RECOVERY_URL:cfg.api+'/naxa/indexer/block',INDEXER_RECOVERY_TOKEN_FILE:cfg.tokenFile,NAXA_SPOT_CHAIN_ID:cfg.chain,NAXA_SPOT_MARKET_ENABLED:'1',NAXA_SPOT_PUBLISHER_ID:'d8-t05-publisher',NAXA_SPOT_MARKETS:'100'});
 const work=path.dirname(process.argv[3]),genesisFile=path.join(work,'node0/config/genesis.json'),bytes=fs.readFileSync(genesisFile),genesis=JSON.parse(bytes),digest=crypto.createHash('sha256').update(bytes).digest('hex');assert.equal(genesis.chain_id,cfg.chain);
 for(const node of ['node1','node2'])assert.equal(crypto.createHash('sha256').update(fs.readFileSync(path.join(work,node,'config/genesis.json'))).digest('hex'),digest);
 process.env.NAXA_SPOT_GENESIS_FILE=genesisFile;process.env.NAXA_SPOT_GENESIS_SHA256=digest;save('30-genesis-source',{chainId:cfg.chain,sha256:digest,height:'0',allThreeNodeFilesEqual:true});
 const redis=require(path.join(ender,'build/src/helpers/redis/redis-controller'));
 const comlinkRedis=require('../../build/src/helpers/redis/redis-controller');
 const functions=require(path.join(ender,'build/src/helpers/postgres/postgres-functions'));
 const caches=require(path.join(ender,'build/src/caches/block-cache'));
 const kafka=require(require.resolve('@dydxprotocol-indexer/kafka',{paths:[ender]}));
 const recovery=require(path.join(ender,'build/src/lib/reliable-consumer'));
 const onMessage=require(path.join(ender,'build/src/lib/on-message'));
 const proto=require('@dydxprotocol-indexer/v4-protos');const records=[],seen=new Set(),original=onMessage.onMessage;
 onMessage.onMessage=async(...args)=>{const message=args[0],block=proto.IndexerTendermintBlock.decode(message.value);if(!seen.has(block.height)){seen.add(block.height);const record={height:block.height,payload:message.value.toString('base64'),chain:cfg.chain};records.push(record);fs.appendFileSync(cfg.records,JSON.stringify(record)+'\n');}return original(...args);};
 await functions.createPostgresFunctions();await redis.connect();await comlinkRedis.connect();await caches.initializeAllCaches();
 await admin(a=>a.setOffsets({groupId:process.env.SERVICE_NAME,topic:'to-ender',partitions:JSON.parse(fs.readFileSync(path.join(E,'28-kafka-start-offsets.json.txt'))).map(x=>({partition:x.partition,offset:x.offset}))}));
 await kafka.initConsumer();await kafka.producer.connect();await kafka.consumer.connect();await kafka.consumer.subscribe({topic:'to-ender',fromBeginning:true});
 kafka.updateOnMessageFunction(async(topic,message,partition)=>{await recovery.acceptIndexerMessage(message,cfg.chain,recovery.recoverFromNode,{topic,partition});});await kafka.startConsumer();
 const wait=async(fn,ms=120000)=>{let last;const end=Date.now()+ms;while(Date.now()<end){try{const result=await fn();if(result)return result;}catch(e){if(e.fatal)throw e;last=e;}await sleep(100);}throw last||Error('SYNC_INCOMPLETE');};
 await wait(async()=>{const state=(await sql('SELECT * FROM indexer_sync_state WHERE id=1'))[0];return state&&state.chainId===cfg.chain&&BigInt(state.projectedHeight)>=4n;},85000);
 const dry=await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(cfg.chain,false);const applied=[];for(let i=0;i<100;i++){const result=await pg.SpotMarketProjectionStore.backfillSpotMarketProjection(cfg.chain,true);applied.push(result);if(result.complete)break;assert(i<99);}save('30-initial-backfill',{dry,applied});
 const express=require('express'),app=express();app.use(express.json({limit:'8kb'}));app.use('/v4/spot',require('../../build/src/controllers/api/v4/spot-market-controller').default);app.use('/v4/spot',require('../../build/src/controllers/api/v4/spot-controller').default);
 const server=http.createServer(app),wss=new WS.Server({server});const{Index}=require(path.join(socks,'build/src/websocket'));const{Subscriptions}=require(path.join(socks,'build/src/lib/subscription'));const subscriptions=new Subscriptions();const index=new Index({onConnection:cb=>wss.on('connection',cb),close:()=>Promise.resolve()},subscriptions);
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const base='http://127.0.0.1:'+server.address().port;process.env.NAXA_SPOT_COMLINK_URL=base;
 const get=async(resource,extra={})=>{const response=await fetch(base+'/v4/spot/'+resource+'?'+new URLSearchParams({chainId:cfg.chain,clobPairId:'100',...extra}),{signal:AbortSignal.timeout(6000)});const value=await response.json();if(response.status!==200)throw Error(value.error||'QUERY_FAILED');return value;};
 let book,bookLog,run=0;
 const startBook=()=>{run++;bookLog=fs.openSync(path.join(E,'30-book-consumer-'+run+'.log.txt'),'w');book=spawn(process.execPath,['--max-old-space-size=128',path.join(bookRoot,'build/src/index.js')],{env:{...process.env},stdio:['ignore',bookLog,bookLog]});};
 const stopBook=async()=>{if(book&&book.exitCode===null){const child=book;child.kill('SIGTERM');await Promise.race([once(child,'exit'),sleep(10000).then(()=>{if(child.exitCode===null){child.kill('SIGKILL');throw Error('BOOK_SHUTDOWN_TIMEOUT');}})]);}if(bookLog!==undefined){fs.closeSync(bookLog);bookLog=undefined;}};
 const reports=[];let busy=false;
 const checkpoint=async request=>{
  await wait(async()=>{const state=(await sql('SELECT * FROM indexer_sync_state WHERE id=1'))[0];return state&&BigInt(state.projectedHeight)>=BigInt(request.height);},12000);
  const view=await wait(()=>get('orderbook'),12000);
  if(request.expected){assert.deepStrictEqual(view.bids,request.expected.bids);assert.deepStrictEqual(view.asks,request.expected.asks);}
  const wsBook=await socketSnapshot(base,'naxa_spot_orderbook',{chainId:cfg.chain,clobPairId:'100'});assert.deepStrictEqual(wsBook.asOf,view.asOf);assert.deepStrictEqual(wsBook.bids,view.bids);assert.deepStrictEqual(wsBook.asks,view.asks);
  const tape=await get('trades',{limit:'100'});assert.equal(tape.nextCursor,null);const source=rawTrades(records,tape.asOf.projectedHeight).filter(t=>t.clobPairId==='100');assert.deepStrictEqual(tape.data,[...source].reverse());if(request.label==='trade'){assert.equal(tape.data.length,1);assert.equal(tape.data[0].baseQuantums,'4000');assert.equal(tape.data[0].quoteQuantums,'2400000');assert.equal(tape.data[0].makerFeeQuoteQuantums,'2400');assert.equal(tape.data[0].takerFeeQuoteQuantums,'2400');}
  const wsTape=await socketSnapshot(base,'naxa_spot_trades',{chainId:cfg.chain,clobPairId:'100',limit:'100'});assert.deepStrictEqual(wsTape.data,tape.data);
  const bars={};for(const resolution of ['1MIN','5MINS','15MINS','30MINS','1HOUR','4HOURS','1DAY']){
   const response=await get('candles',{resolution,limit:'100'});const expected=oracleCandles(source,resolution).filter(b=>b.startedAt>=response.start&&b.startedAt<response.end),actual=response.data.filter(b=>!b.synthetic).map(({revision,...b})=>b);assert.deepStrictEqual(actual,expected);bars[resolution]=response;
  }
  const wsBars=await socketSnapshot(base,'naxa_spot_candles',{chainId:cfg.chain,clobPairId:'100',resolution:'1MIN',limit:'100'});assert.deepStrictEqual(wsBars.data,bars['1MIN'].data);
  const shortRows=await sql('SELECT count(*)::text AS n FROM spot_orders WHERE "clientId" IN (9001,9002)');assert.equal(shortRows[0].n,'0');
  assert.equal((await sql('SELECT count(*)::text AS n FROM fills'))[0].n,'0');assert.equal((await sql('SELECT count(*)::text AS n FROM candles'))[0].n,'0');
  let script;
  if(['short-open','trade'].includes(request.label)){
   const configFile=path.join(E,'33-script-'+request.label+'-config.json.txt'),evidenceFile=path.join(E,'33-script-'+request.label+'-result.json.txt');
   fs.writeFileSync(configFile,JSON.stringify({http:base,ws:base.replace('http:','ws:'),chainId:cfg.chain,clobPairId:'100',resolution:'1MIN',evidence:evidenceFile}));
   const scriptPath=path.resolve(__dirname,'../../../scripts/build/src/spot-market-verify.js');
   const command=[process.execPath,scriptPath,configFile];await require('node:util').promisify(require('node:child_process').execFile)(command[0],command.slice(1),{timeout:125000,maxBuffer:1024*1024});script={command,exitCode:0,evidence:evidenceFile};
  }
  const result={script,status:'PASS',label:request.label,chainId:cfg.chain,source:cfg.api,projectionHeight:tape.asOf.projectedHeight,book:view,websocketBook:wsBook,trades:tape,rawSourceTrades:source,candles:bars,shortOrdersNotPersisted:true,perpetualFactsUnchanged:true};save('31-checkpoint-'+request.label,result);reports.push({label:request.label,height:tape.asOf.projectedHeight,trades:String(tape.data.length),bookVersion:view.asOf});return{status:'PASS',label:request.label,height:tape.asOf.projectedHeight};
 };
 app.post('/t05/checkpoint',async(req,res)=>{if(busy)return res.status(409).json({status:'BUSY'});busy=true;try{return res.json(await checkpoint(req.body));}catch(e){save('31-checkpoint-error-'+req.body.label,{error:e.stack});return res.status(500).json({status:'FAIL',error:e.message});}finally{busy=false;}});
 app.post('/t05/restart',async(req,res)=>{if(busy)return res.status(409).json({status:'BUSY'});busy=true;try{const before=await wait(()=>get('orderbook'));await stopBook();startBook();const after=await wait(async()=>{const value=await get('orderbook');return value.asOf.snapshotId!==before.asOf.snapshotId&&value;});assert.deepStrictEqual(after.asks,before.asks);save('32-consumer-restart',{before,after,newCompleteSnapshot:true});return res.json({status:'PASS',snapshotId:after.asOf.snapshotId});}catch(e){return res.status(500).json({status:'FAIL',error:e.message});}finally{busy=false;}});
 try{
  startBook();await wait(()=>{if(book.exitCode!==null){const e=Error('BOOK_PROCESS_EXIT_'+book.exitCode);e.fatal=true;throw e;}return get('orderbook');},85000);fs.writeFileSync(cfg.ready,JSON.stringify({http:base,websocket:base.replace('http:','ws:'),schema:SCHEMA}));save('30-driver-ready',{chainId:cfg.chain,http:base,schema:SCHEMA});
  await wait(async()=>fs.existsSync(cfg.finish),60*60*1000);const finish=JSON.parse(fs.readFileSync(cfg.finish));await wait(async()=>{const state=(await sql('SELECT * FROM indexer_sync_state WHERE id=1'))[0];return BigInt(state.projectedHeight)>=BigInt(finish.height);});
  assert(reports.some(x=>x.label==='short-open'));assert(reports.some(x=>x.label==='short-cancelled'));assert(reports.some(x=>x.label==='short-expired'));assert(reports.some(x=>x.label==='trade'&&BigInt(x.trades)>0n));
  const result={status:'PASS',scope:'real three-validator regtest market read flow; not public network or production acceptance',reports};fs.writeFileSync(cfg.result,JSON.stringify(result,null,2));console.log('T05_REAL_MARKET_PASS '+JSON.stringify(reports));
 }finally{
  await stopBook();await kafka.consumer.disconnect();await kafka.producer.disconnect();await index.close();subscriptions.stop();for(const client of wss.clients)client.terminate();await new Promise(resolve=>wss.close(resolve));await new Promise(resolve=>server.close(resolve));redis.redisClient.end(true);comlinkRedis.redisClient.end(true);comlinkRedis.redisReadOnlyClient.end(true);await pg.SpotMarketConnections.close();
 }
}
main().catch(async error=>{console.error(error);try{await pg.SpotMarketConnections.close();}finally{process.exitCode=1;}});
