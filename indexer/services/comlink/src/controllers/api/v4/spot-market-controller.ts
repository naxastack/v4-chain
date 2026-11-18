import express from 'express';
import {SpotMarketReadStore} from '@dydxprotocol-indexer/postgres';
import {redisClient} from '../../../helpers/redis/redis-controller';
const router:express.Router=express.Router();
for(const resource of ['orderbook','trades','candles'])router.get('/'+resource,async(req,res)=>{
 res.setHeader('Cache-Control','no-store');try{
  const q:SpotMarketReadStore.MarketQuery={};for(const [k,v]of Object.entries(req.query)){if(typeof v!=='string'||v.length>4096)throw new SpotMarketReadStore.SpotMarketReadError('INVALID_QUERY',400);q[k]=v;}
  const result=await SpotMarketReadStore.readSpotMarket(resource,q,key=>new Promise((resolve,reject)=>{const timer=setTimeout(()=>reject(Error('BOOK_STALE')),2000);redisClient.get(key,(e,value)=>{clearTimeout(timer);e?reject(e):resolve(value);});}));
  return res.json(result);
 }catch(e){return res.status(e instanceof SpotMarketReadStore.SpotMarketReadError?e.status:503).json({error:e instanceof SpotMarketReadStore.SpotMarketReadError?e.code:'PROJECTION_UNAVAILABLE',status:'syncing'});}
});
export default router;
