const{test,after}=require('node:test');const assert=require('node:assert/strict');const{once}=require('node:events');const WebSocket=require('ws');
const{SpotMarketSubscriptions}=require('../../build/src/lib/spot-market-subscription');const{knexPrimary}=require('@dydxprotocol-indexer/postgres/build/src/helpers/knex');
after(async()=>knexPrimary.destroy());
function first(ws,predicate,timeout=4000){return new Promise((resolve,reject)=>{const timer=setTimeout(()=>{ws.off('message',on);reject(Error('MESSAGE_TIMEOUT'));},timeout);const on=raw=>{const message=JSON.parse(raw.toString());if(predicate(message)){clearTimeout(timer);ws.off('message',on);resolve(message);}};ws.on('message',on);});}
async function fixture(run){let stored=[{eventId:'01',baseQuantums:'2'}],version='1';const manager=new SpotMarketSubscriptions(async()=>({status:'ready',changeCursor:version,asOf:{projectedHeight:'42'},data:stored}),async()=>({rows:[{changeId:'2',kind:'trade',object:{eventId:'02'},blockHeight:'42'}],overflow:false,expired:false,asOf:'42'}));
 const server=new WebSocket.Server({host:'127.0.0.1',port:0});server.on('connection',ws=>ws.on('message',raw=>manager.handle(ws,JSON.parse(raw.toString()))));await once(server,'listening');const client=new WebSocket('ws://127.0.0.1:'+server.address().port);await once(client,'open');
 try{await run({client,url:'ws://127.0.0.1:'+server.address().port,manager,setRows:rows=>{stored=rows;version='2';}});}finally{client.terminate();for(const ws of server.clients){manager.remove(ws);ws.terminate();}await new Promise(resolve=>server.close(resolve));}
}
test('M09 actual websocket sends snapshot then committed change and reconnect re-queries',()=>fixture(async({client,url,setRows})=>{
 const q={chainId:'test',clobPairId:'100'};let pending=first(client,m=>m.type==='subscribed');client.send(JSON.stringify({type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify(q)}));assert.equal((await pending).contents.data[0].eventId,'01');
 pending=first(client,m=>m.contents?.kind==='change');assert.equal((await pending).contents.data.eventId,'02');setRows([{eventId:'01'},{eventId:'02'}]);
 client.terminate();const second=new WebSocket(url);await once(second,'open');
 pending=first(second,m=>m.type==='subscribed');second.send(JSON.stringify({type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify(q)}));assert.equal((await pending).contents.data.length,2);second.terminate();
}));
test('M20 actual websocket refuses fifth market subscription',()=>fixture(async({client})=>{
 for(let i=0;i<4;i++){const p=first(client,m=>m.type==='subscribed');client.send(JSON.stringify({type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify({chainId:'test',clobPairId:String(i)})}));await p;}
 const p=first(client,m=>m.type==='error');client.send(JSON.stringify({type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify({chainId:'test',clobPairId:'9'})}));assert.equal((await p).contents.error,'SUBSCRIPTION_LIMIT');
}));
test('M20 invalid account-scoped query is refused before reading',()=>fixture(async({client})=>{
 const p=first(client,m=>m.type==='error');client.send(JSON.stringify({type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify({chainId:'test',clobPairId:'100',owner:'alice'})}));assert.equal((await p).contents.error,'INVALID_QUERY');
}));

test('M20 oversized snapshots close before sending partial contents',async()=>{
 const{EventEmitter}=require('node:events');class Fake extends EventEmitter{constructor(){super();this.readyState=1;this.bufferedAmount=0;this.messages=[];}send(raw,callback){this.messages.push(JSON.parse(raw));if(callback)callback();}close(code){this.code=code;this.readyState=3;this.emit('close');}}
 const ws=new Fake(),manager=new SpotMarketSubscriptions(async()=>({status:'ready',changeCursor:'0',data:['x'.repeat(1024*1024)]}));
 manager.handle(ws,{type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify({chainId:'test',clobPairId:'100'})});await new Promise(resolve=>setImmediate(resolve));assert.equal(ws.code,1013);assert.equal(manager.count(ws),0);assert(ws.messages.every(m=>m.type!=='subscribed'));
});
test('M20 pending callbacks are bounded at128 then require a new snapshot',async()=>{
 const{EventEmitter}=require('node:events');class Fake extends EventEmitter{constructor(){super();this.readyState=1;this.bufferedAmount=0;this.messages=[];}send(raw){this.messages.push(JSON.parse(raw));}close(code){this.code=code;this.readyState=3;this.emit('close');}}
 let next=1;const ws=new Fake(),manager=new SpotMarketSubscriptions(async()=>({status:'ready',changeCursor:'0',data:[]}),async()=>({rows:Array.from({length:100},()=>({changeId:String(next++),kind:'trade',object:{eventId:String(next)}})),expired:false,overflow:false,asOf:'42'}));
 manager.handle(ws,{type:'subscribe',channel:'naxa_spot_trades',id:JSON.stringify({chainId:'test',clobPairId:'100'})});await new Promise(resolve=>ws.once('close',resolve));assert.equal(ws.code,1013);assert.equal(ws.messages.filter(m=>m.type!=='error').length,128);assert.equal(manager.count(ws),0);
});
