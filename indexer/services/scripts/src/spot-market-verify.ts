import {readFileSync,writeFileSync} from 'fs';
import {getJSON} from './spot-client-workflow';
interface Config{http:string,ws:string,chainId:string,clobPairId:string,evidence:string,resolution:string,sourceSnapshot?:string}
interface Socket{addEventListener(type:string,callback:(event:any)=>void):void;send(text:string):void;close():void}
function socketSnapshot(url:string,channel:string,query:Record<string,string>):Promise<any>{
 const Constructor=(globalThis as any).WebSocket as new(url:string)=>Socket;
 return new Promise((resolve,reject)=>{const socket=new Constructor(url),timer=setTimeout(()=>{socket.close();reject(Error('SYNC_INCOMPLETE'));},120000);
 const close=()=>{clearTimeout(timer);socket.close();};socket.addEventListener('open',()=>socket.send(JSON.stringify({type:'subscribe',channel,id:JSON.stringify(query)})));
 socket.addEventListener('message',event=>{try{const value=JSON.parse(String(event.data));if(value.channel!==channel)return;if(value.type==='subscribed'&&value.contents?.kind==='snapshot'){close();resolve(value.contents);}}catch(e){close();reject(e);}});
 socket.addEventListener('error',()=>{close();reject(Error('WEBSOCKET_FAILED'));});
 });
}
export async function verifyMarket(config:Config):Promise<void>{
 if(!config.chainId||!config.clobPairId||!config.evidence)throw Error('INVALID_CONFIG');
 const report:any={scope:'isolated market read validation',chainId:config.chainId,clobPairId:config.clobPairId,status:'started',observations:[]};
 const save=()=>writeFileSync(config.evidence,JSON.stringify(report,null,2),{mode:0o600});save();
 const query={chainId:config.chainId,clobPairId:config.clobPairId};
 try{
  for(const resource of ['orderbook','trades','candles']){
   const scope=resource==='candles'?{...query,resolution:config.resolution}:query;
   const endpoint=new URL('/v4/spot/'+resource,config.http);Object.entries(scope).forEach(([k,v])=>endpoint.searchParams.set(k,v));
   const first:any=await getJSON(endpoint.toString());if(first.status!=='ready')throw Error('SYNC_INCOMPLETE');
   const channel='naxa_spot_'+resource;
   const snapshot=await socketSnapshot(config.ws,channel,scope);
   const second:any=await getJSON(endpoint.toString());
   report.observations.push({resource,first,websocket:snapshot,requery:second});save();
   if(resource==='orderbook'){
    if(JSON.stringify(first.asOf)!==JSON.stringify(snapshot.asOf)||JSON.stringify(first.asOf)!==JSON.stringify(second.asOf))throw Error('BOOK_VERSION_MOVED');
    if(JSON.stringify(first.bids)!==JSON.stringify(second.bids)||JSON.stringify(first.asks)!==JSON.stringify(second.asks))throw Error('BOOK_SNAPSHOT_MISMATCH');
    if(config.sourceSnapshot){const source=JSON.parse(readFileSync(config.sourceSnapshot,'utf8'));if(JSON.stringify(source.asOf)!==JSON.stringify(first.asOf)||JSON.stringify(source.bids)!==JSON.stringify(first.bids)||JSON.stringify(source.asks)!==JSON.stringify(first.asks))throw Error('NODE_BOOK_MISMATCH');report.nodeReferenceChecked=true;}
   }else{
    if(first.asOf.projectedHeight!==snapshot.asOf.projectedHeight||first.asOf.projectedHeight!==second.asOf.projectedHeight)throw Error('PROJECTION_WATERMARK_MOVED');
    if(JSON.stringify(first.data)!==JSON.stringify(snapshot.data)||JSON.stringify(first.data)!==JSON.stringify(second.data))throw Error('PROJECTION_SNAPSHOT_MISMATCH');
   }
  }
  report.status='read_snapshots_verified';report.acceptance=false;report.limitations=['does_not_replace_live_order_and_fill_tests','node_reference_required_for_full_book_acceptance'];save();
 }catch(e){report.status='not_verified';report.error=e.message;save();throw e;}
}
if(require.main===module){const file=process.argv[2];if(!file)throw Error('CONFIG_REQUIRED');verifyMarket(JSON.parse(readFileSync(file,'utf8'))).catch(e=>{console.error(e);process.exitCode=1;});}
