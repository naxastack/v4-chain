import {Kafka} from 'kafkajs';
import redis from 'redis';
import {SpotOrderbook,SpotMarketCatalog,SpotMarketConnections,SpotMarketReadStore} from '@dydxprotocol-indexer/postgres';
import {decodeSpotRecord} from './source-consumer';
import {bookKey,loadBook,saveBook} from './book-store';
export async function main():Promise<void>{
 const chainId=process.env.NAXA_SPOT_CHAIN_ID||'',publisherId=process.env.NAXA_SPOT_PUBLISHER_ID||'';
 const markets=(process.env.NAXA_SPOT_MARKETS||'').split(',').filter(Boolean);
 if(!chainId || !publisherId || !/^[a-zA-Z0-9_.-]{1,128}$/.test(chainId) || !/^[a-zA-Z0-9_.-]{1,128}$/.test(publisherId) || !markets.length || markets.length>64 || new Set(markets).size!==markets.length)throw Error('SOURCE_CONFIGURATION_REQUIRED');
 const client=redis.createClient(process.env.REDIS_URL||'redis://127.0.0.1:6382');client.on('error',e=>console.error('SPOT_BOOK_REDIS_ERROR',e.message));
 const kafka=new Kafka({clientId:'naxa-spot-orderbook',brokers:(process.env.KAFKA_BROKER_URLS||'127.0.0.1:9092').split(',')});
 const consumer=kafka.consumer({groupId:'naxa-spot-orderbook-v1-'+chainId+'-'+publisherId,allowAutoTopicCreation:false});
 try{
  const admin=kafka.admin();await admin.connect();let bounds:{low:string,high:string};
  try{
   const meta=await admin.fetchTopicMetadata({topics:['to-spot-orderbook']});if(meta.topics.length!==1||meta.topics[0].partitions.length!==1)throw Error('SINGLE_PARTITION_REQUIRED');
   const offsets=await admin.fetchTopicOffsets('to-spot-orderbook');if(offsets.length!==1)throw Error('SINGLE_PARTITION_REQUIRED');bounds={low:offsets[0].low,high:offsets[0].high};
  }finally{await admin.disconnect();}
  for(const market of markets){
   if(!await SpotMarketCatalog.resolveSpotMarket(chainId,market))throw Error('MARKET_NOT_FOUND');
   const key=bookKey(chainId,publisherId,market),before=await loadBook(client,key);
   const recovery=await SpotMarketReadStore.loadLongRecovery(chainId,market);
   const state=before?JSON.parse(before):{sequence:'0',sourceEpoch:'',committedHeight:'0',seenAt:0};state.status='waiting_snapshot';state.orders=recovery.orders;state.recoverySourceHeight=recovery.height;state.recoveryLongCount=String(Object.keys(recovery.orders).length);state.recoveryLimited=recovery.limited;delete state.candidate;
   // The Redis content offset may outlive broker retention or an isolated topic reset.
   // Never let a stale high offset suppress all subsequent complete checkpoints.
   if(state.kafkaOffset!==undefined && (!/^[0-9]+$/.test(String(state.kafkaOffset)) || BigInt(state.kafkaOffset)<BigInt(bounds.low)-1n || BigInt(state.kafkaOffset)>=BigInt(bounds.high))){
    delete state.kafkaOffset;state.sourceEpoch='';state.sequence='0';state.committedHeight='0';state.seenAt=0;delete state.snapshotId;delete state.fingerprint;
    console.error('SPOT_BOOK_OFFSET_RESET',market,bounds.low,bounds.high);
   }
   await saveBook(client,key,before,JSON.stringify(state));
  }
  await consumer.connect();await consumer.subscribe({topic:'to-spot-orderbook',fromBeginning:true});
  let closing:Promise<void>|undefined;const close=():Promise<void>=>closing||(closing=(async()=>{await consumer.disconnect();client.quit();await SpotMarketConnections.close();})());
  process.once('SIGTERM',()=>{close().catch(e=>console.error(e));});process.once('SIGINT',()=>{close().catch(e=>console.error(e));});
  await consumer.run({autoCommit:false,eachMessage:async({topic,partition,message})=>{
   const header=(key:string):string=>{const v=message.headers?.['naxa-spot-'+key];return v!==undefined&&!Array.isArray(v)?v.toString():'';};
   const selectedMarket=header('clobPairId');
   if(header('chainId')&&header('chainId')!==chainId){await consumer.commitOffsets([{topic,partition,offset:(BigInt(message.offset)+1n).toString()}]);return;}
   let record;
   try{record=decodeSpotRecord(message.headers,message.value);}catch(e){
    if(header('chainId')!==chainId||header('publisherId')!==publisherId||!markets.includes(selectedMarket))throw e;
    const key=bookKey(chainId,publisherId,selectedMarket),before=await loadBook(client,key),state=before?JSON.parse(before):{};
    state.status='waiting_snapshot';state.orders={};delete state.candidate;state.kafkaOffset=message.offset;
    await saveBook(client,key,before,JSON.stringify(state));await consumer.commitOffsets([{topic,partition,offset:(BigInt(message.offset)+1n).toString()}]);console.error('SPOT_BOOK_BAD_FRAME',e.message);return;
   }
   if(record.chainId!==chainId){await consumer.commitOffsets([{topic,partition,offset:(BigInt(message.offset)+1n).toString()}]);return;}
   if(record.publisherId!==publisherId||!markets.includes(record.clobPairId))throw Error('UNVERIFIED_SOURCE');
   const key=bookKey(chainId,publisherId,record.clobPairId),before=await loadBook(client,key),old=before?JSON.parse(before):undefined;
   if(old?.kafkaOffset!==undefined && BigInt(message.offset)<=BigInt(old.kafkaOffset)){await consumer.commitOffsets([{topic,partition,offset:(BigInt(message.offset)+1n).toString()}]);return;}
   const book=new SpotOrderbook.SpotBook({chainId,publisherId,clobPairId:record.clobPairId},old);
   try{book.ingest(record);}catch(e){book.state.status='waiting_snapshot';delete book.state.candidate;console.error('SPOT_BOOK_INVALIDATED',e.message);}
   book.state.kafkaOffset=message.offset;
   try{await saveBook(client,key,before,JSON.stringify(book.state));}catch(e){
    if(e.message!=='RESOURCE_LIMIT')throw e;
    book.state.status='waiting_snapshot';book.state.orders={};delete book.state.candidate;
    await saveBook(client,key,before,JSON.stringify(book.state));console.error('SPOT_BOOK_RESOURCE_LIMIT');
   }
   await consumer.commitOffsets([{topic,partition,offset:(BigInt(message.offset)+1n).toString()}]);
  }});
 }catch(e){await consumer.disconnect().catch(()=>undefined);client.end(true);await SpotMarketConnections.close();throw e;}
}
if(require.main===module)main().catch(e=>{console.error(e);process.exitCode=1;});
