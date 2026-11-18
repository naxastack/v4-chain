import {SpotMarketProjectionStore,SpotMarketConnections} from '@dydxprotocol-indexer/postgres';
export async function main(args:string[]):Promise<void>{
 const chainId=args[0],apply=args[1]==='--apply';if(!chainId||args.length>2||(args[1]&&args[1]!=='--apply'))throw Error('USAGE: backfill-spot-market CHAIN_ID [--apply]');
 try{for(let batches=0;batches<1000;batches++){
  const report=await SpotMarketProjectionStore.backfillSpotMarketProjection(chainId,apply,1000);console.log(JSON.stringify(report));
  if(!apply||report.complete)return;
 }throw Error('BACKFILL_BATCH_LIMIT');}finally{await SpotMarketConnections.close();}
}
if(require.main===module)main(process.argv.slice(2)).catch(e=>{console.error(e);process.exitCode=1;});
