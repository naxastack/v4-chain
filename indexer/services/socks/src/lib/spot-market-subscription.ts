import WebSocket from 'ws';
import http from 'http';
import https from 'https';
import {SpotMarketReadStore,SpotMarketNotificationStore} from '@dydxprotocol-indexer/postgres';
const resources:Record<string,string>={naxa_spot_orderbook:'orderbook',naxa_spot_trades:'trades',naxa_spot_candles:'candles'};
async function bookSnapshot(q:SpotMarketReadStore.MarketQuery):Promise<any>{
 const base=process.env.NAXA_SPOT_COMLINK_URL;if(!base)throw Error('UNVERIFIED_SOURCE');
 const url=new URL('/v4/spot/orderbook',base);for(const [k,v]of Object.entries(q))if(v!==undefined)url.searchParams.set(k,v);
 if(!['http:','https:'].includes(url.protocol))throw Error('INVALID_SOURCE');
 return new Promise((resolve,reject)=>{
  const request=(url.protocol==='https:'?https:http).get(url,{timeout:2000},response=>{
   let text='',bytes=0;response.on('data',(chunk:Buffer)=>{bytes+=chunk.length;if(bytes>1024*1024){response.destroy();reject(Error('SNAPSHOT_LIMIT'));return;}text+=chunk.toString();});
   response.on('end',()=>{try{const value=JSON.parse(text);if(response.statusCode!==200)throw Error(value.error||'BOOK_SYNCING');resolve(value);}catch(e){reject(e);}});response.on('error',reject);
  });request.on('timeout',()=>request.destroy(Error('BOOK_STALE')));request.on('error',reject);
 });
}
export class SpotMarketSubscriptions{
 private entries=new Map<WebSocket,Map<string,()=>void>>();private pending=new WeakMap<WebSocket,number>();
 constructor(private read=async(resource:string,q:SpotMarketReadStore.MarketQuery):Promise<any>=>resource==='orderbook'?bookSnapshot(q):SpotMarketReadStore.readSpotMarket(resource,q),private changes=(chain:string,market:string,cursor:string,limit:number)=>SpotMarketNotificationStore.marketChanges(chain,market,cursor,limit)){}
 public count(ws:WebSocket):number{return this.entries.get(ws)?.size||0;}
 public remove(ws:WebSocket):void{this.entries.get(ws)?.forEach(cancel=>cancel());this.entries.delete(ws);}
 public handle(ws:WebSocket,message:{type:string,channel?:string,id?:string}):boolean{
  const resource=resources[message.channel||''];if(!resource)return false;const key=JSON.stringify([message.channel,message.id]);let entries=this.entries.get(ws);
  const send=(contents:any,type='channel_data'):boolean=>{
   if(ws.readyState!==WebSocket.OPEN)return false;
   const raw=JSON.stringify({type,channel:message.channel,id:message.id,contents});const count=this.pending.get(ws)||0;
   if(Buffer.byteLength(raw)>1024*1024||ws.bufferedAmount>1024*1024||count>=128){this.remove(ws);ws.send(JSON.stringify({type:'error',error:'RESNAPSHOT_REQUIRED',resnapshotRequired:true}));ws.close(1013,'RESNAPSHOT_REQUIRED');return false;}
   this.pending.set(ws,count+1);ws.send(raw,()=>this.pending.set(ws,Math.max(0,(this.pending.get(ws)||1)-1)));return true;
  };
  if(message.type==='unsubscribe'){entries?.get(key)?.();entries?.delete(key);send({},'unsubscribed');return true;}
  if(message.type!=='subscribe'){send({error:'INVALID_QUERY'},'error');return true;}
  let q:SpotMarketReadStore.MarketQuery;
  try{if(!message.id||message.id.length>4096)throw Error();q=JSON.parse(message.id);if(!q||Array.isArray(q)||typeof q!=='object'||Object.values(q).some(v=>typeof v!=='string'))throw Error();SpotMarketReadStore.validateMarketQuery(resource,q);}catch{send({error:'INVALID_QUERY'},'error');return true;}
  if(!entries){entries=new Map();this.entries.set(ws,entries);ws.once('close',()=>this.remove(ws));}
  if(entries.has(key))return true;if(entries.size>=4){send({error:'SUBSCRIPTION_LIMIT'},'error');return true;}
  let closed=false,busy=false,cursor:string|undefined,bookVersion='';
  const cancel=():void=>{closed=true;clearInterval(timer);};
  const poll=async():Promise<void>=>{
   if(closed||busy)return;if(ws.readyState!==WebSocket.OPEN){cancel();entries!.delete(key);return;}busy=true;
   try{
    if(cursor===undefined){
     const view=await this.read(resource,q);if(closed)return;
     if(view.status!=='ready')throw Error('PROJECTION_SYNCING');
     const next=resource==='orderbook'?view.asOf.sequence:view.changeCursor;
     if(typeof next!=='string'||!/^(0|[1-9][0-9]*)$/.test(next))throw Error('PROJECTION_UNAVAILABLE');
     if(send({kind:'snapshot',...view},'subscribed')){cursor=next;bookVersion=JSON.stringify(view.asOf);}
    }else if(resource==='orderbook'){
     const view=await this.read(resource,q);if(closed)return;const version=JSON.stringify(view.asOf);
     if(version!==bookVersion&&send({kind:'change',replace:true,...view})){bookVersion=version;cursor=view.asOf.sequence;}
    }else{
     const page=await this.changes(q.chainId!,q.clobPairId!,cursor,100);if(closed)return;
     if(page.expired||page.overflow){send({kind:'resync_required',resnapshotRequired:true,reason:'CURSOR_GAP'});cursor=undefined;return;}
     const kind=resource==='trades'?'trade':'candle';
     for(const change of page.rows){
      if(change.kind===kind&&(kind!=='candle'||change.object.resolution===q.resolution)){
       if(!send({kind:'change',cursor:change.changeId,asOf:{projectedHeight:page.asOf},data:change.object}))return;
      }
      cursor=change.changeId;
     }
    }
   }catch(e){if(!closed){send({kind:'resync_required',status:'syncing',reason:e.message,resnapshotRequired:true});cursor=undefined;}}
   finally{busy=false;}
  };
  const timer=setInterval(()=>{poll().catch(()=>undefined);},1000);entries.set(key,cancel);poll().catch(()=>undefined);return true;
 }
}
