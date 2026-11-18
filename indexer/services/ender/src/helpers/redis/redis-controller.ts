import { redis as redisLib } from '@dydxprotocol-indexer/redis';
// Use the type of the existing Redis package's factory, not an undeclared dependency.
type RedisClient = ReturnType<typeof redisLib.createRedisClient>['client'];

import config from '../../config';

const res: {
  client: RedisClient,
  connect: () => Promise<void>,
} = redisLib.createRedisClient(config.REDIS_URL, config.REDIS_RECONNECT_TIMEOUT_MS);

export const redisClient: RedisClient = res.client;
export const connect = res.connect;
