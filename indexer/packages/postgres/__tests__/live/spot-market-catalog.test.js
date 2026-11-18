const{test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),os=require('node:os'),path=require('node:path'),crypto=require('node:crypto');
const{genesisCatalog}=require('../../src/stores/spot-market-catalog');
const{validateMarketQuery}=require('../../src/stores/spot-market-read-store');
test('M13 genesis catalog works with no projected market row and preserves provenance',()=>{
 const dir=fs.mkdtempSync(path.join(os.tmpdir(),'naxa-t05-catalog-')),file=path.join(dir,'genesis.json'),oldFile=process.env.NAXA_SPOT_GENESIS_FILE,oldHash=process.env.NAXA_SPOT_GENESIS_SHA256;
 try{const text=JSON.stringify({chain_id:'t05',initial_height:'1',app_state:{clob:{clob_pairs:[{id:100,spot_clob_metadata:{base_asset_id:2,quote_asset_id:0}}]},assets:{assets:[{id:2,atomic_resolution:-8},{id:0,atomic_resolution:-6}]}}});fs.writeFileSync(file,text);process.env.NAXA_SPOT_GENESIS_FILE=file;process.env.NAXA_SPOT_GENESIS_SHA256=crypto.createHash('sha256').update(text).digest('hex');
 const g=genesisCatalog('t05','100');assert.equal(g.available,true);assert.equal(g.height,'0');assert.equal(g.assets[0].atomic_resolution,'-8');assert.equal(g.markets.length,1);
 assert.equal(genesisCatalog('wrong-chain','100').available,false);process.env.NAXA_SPOT_GENESIS_SHA256='ab'.repeat(32);assert.equal(genesisCatalog('t05','100').rawIntegersOnly,true);
 const bad='{"chain_id":"t05","unsafe":9007199254740993}';fs.writeFileSync(file,bad);process.env.NAXA_SPOT_GENESIS_SHA256=crypto.createHash('sha256').update(bad).digest('hex');assert.equal(genesisCatalog('t05','100').available,false);
 fs.truncateSync(file,33*1024*1024);assert.equal(genesisCatalog('t05','100').available,false);
 }finally{if(oldFile===undefined)delete process.env.NAXA_SPOT_GENESIS_FILE;else process.env.NAXA_SPOT_GENESIS_FILE=oldFile;if(oldHash===undefined)delete process.env.NAXA_SPOT_GENESIS_SHA256;else process.env.NAXA_SPOT_GENESIS_SHA256=oldHash;fs.rmSync(dir,{recursive:true});}
});
test('M20 public market scope rejects unknown parameters, excessive pages and missing market',()=>{
 for(const q of [{chainId:'t05'},{chainId:'t05',clobPairId:'100',owner:'alice'},{chainId:'t05',clobPairId:'100',limit:'101'},{chainId:'t05',clobPairId:'4294967296'}])assert.throws(()=>validateMarketQuery('trades',q),/INVALID_QUERY/);
 assert.doesNotThrow(()=>validateMarketQuery('trades',{chainId:'t05',clobPairId:'100',limit:'100'}));
});
