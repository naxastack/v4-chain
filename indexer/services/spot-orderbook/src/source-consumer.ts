import {OffChainUpdateV1} from '@dydxprotocol-indexer/v4-protos';
import {SpotOrderbook,SpotMarketMath} from '@dydxprotocol-indexer/postgres';
import {IHeaders} from 'kafkajs';
function integer(v:any):string{const s=typeof v==='string'?v:v?.toString();SpotMarketMath.unsigned(s);return s;}
function id(v:any,market:string):string{
 if(!v?.subaccountId || integer(v.clobPairId)!==market)throw Error('INVALID_ORDER_MARKET');
 return[v.subaccountId.owner,integer(v.subaccountId.number),integer(v.clientId),integer(v.orderFlags),market].join('/');
}
function order(v:any,market:string):SpotOrderbook.BookOrder{
 if(!v)throw Error('INVALID_ORDER');return{id:id(v.orderId,market),side:integer(v.side),quantums:integer(v.quantums),subticks:integer(v.subticks),totalFilled:'0',goodTilBlock:integer(v.goodTilBlock??0),goodTilBlockTime:integer(v.goodTilBlockTime??0)};
}
export function decodeSpotRecord(headers:IHeaders|undefined,raw:Buffer|null):SpotOrderbook.BookRecord{
 const get=(name:string):string=>{const v=headers?.['naxa-spot-'+name];if(v===undefined || Array.isArray(v))return '';const s=v.toString();if(s.length>512)throw Error('INVALID_SOURCE_FRAME');return s;};
 const market=get('clobPairId');const record:SpotOrderbook.BookRecord={version:get('version'),chainId:get('chainId'),publisherId:get('publisherId'),sourceEpoch:get('sourceEpoch'),clobPairId:market,sequence:get('sequence'),kind:get('kind'),committedHeight:get('committedHeight'),blockTime:get('blockTime'),publishedAt:get('publishedAt')||undefined,snapshotId:get('snapshotId')||undefined,count:get('count')||undefined,digest:get('digest')||undefined};
 if(['delta','snapshot_order'].includes(record.kind)){
  if(!raw || raw.length>4*1024*1024)throw Error('INVALID_SOURCE_FRAME');record.raw=raw;
  const u=OffChainUpdateV1.decode(raw);
  if(u.orderPlace)record.update={kind:'place',order:order(u.orderPlace.order,market)};
  else if(u.orderRemove)record.update={kind:'remove',id:id(u.orderRemove.removedOrderId,market)};
  else if(u.orderUpdate)record.update={kind:'update',id:id(u.orderUpdate.orderId,market),totalFilled:integer(u.orderUpdate.totalFilledQuantums)};
  else if(u.orderReplace)record.update={kind:'replace',oldId:id(u.orderReplace.oldOrderId,market),order:order(u.orderReplace.order,market)};
  else throw Error('INVALID_UPDATE');
 }else if(raw && raw.length)throw Error('INVALID_CONTROL_FRAME');
 return record;
}
