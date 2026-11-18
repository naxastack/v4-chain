import {RedisClient} from 'redis';
import {promisify} from 'util';
export const CAS_SCRIPT=`
local old=redis.call('GET',KEYS[1]) or ''
if old~=ARGV[1] then return 0 end
local previous=tonumber(redis.call('HGET',KEYS[3],KEYS[1]) or string.len(old))
local size=string.len(ARGV[2])
local total=tonumber(redis.call('GET',KEYS[2]) or '0')
if total-previous+size>67108864 then return -1 end
redis.call('SET',KEYS[1],ARGV[2])
redis.call('SET',KEYS[2],total-previous+size)
redis.call('HSET',KEYS[3],KEYS[1],size)
return 1
`;
export function bookKey(chainId:string,publisherId:string,market:string):string{
 return 'naxa:spot:book:v1:'+chainId+':'+publisherId+':'+market;
}
export async function loadBook(client:RedisClient,key:string):Promise<string>{return (await promisify(client.get).bind(client)(key))||'';}
export async function saveBook(client:RedisClient,key:string,before:string,after:string):Promise<void>{
 const reply=await new Promise<number>((resolve,reject)=>client.eval(CAS_SCRIPT,3,key,'naxa:spot:book:v1:total-bytes','naxa:spot:book:v1:sizes',before,after,(e,r)=>e?reject(e):resolve(Number(r))));
 if(reply!==1)throw Error(reply===-1?'RESOURCE_LIMIT':'BOOK_CAS_CONFLICT');
}
