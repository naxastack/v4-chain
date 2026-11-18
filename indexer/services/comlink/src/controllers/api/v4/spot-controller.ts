import { PublicReadStore } from '@dydxprotocol-indexer/postgres';
import express from 'express';

const router: express.Router = express.Router();
const resources = ['accounts', 'balances', 'orders', 'fills', 'operation-skips', 'transfers',
  'btc/addresses', 'btc/deposits', 'btc/withdrawals', 'catalog', 'sync'];
for (const resource of resources) {
  router.get(`/${resource}`, async (req, res) => {
    res.setHeader('Cache-Control', 'no-store');
    try {
      const query: PublicReadStore.Query = {};
      for (const [key, value] of Object.entries(req.query)) {
        if (typeof value !== 'string' || value.length > 4096) throw new PublicReadStore.PublicReadError('INVALID_QUERY', 400);
        query[key] = value;
      }
      return res.json(await PublicReadStore.readSnapshot(resource, query));
    } catch (error) {
      const known = error instanceof PublicReadStore.PublicReadError;
      return res.status(known ? error.status : 503).json({ error: known ? error.code : 'PROJECTION_UNAVAILABLE' });
    }
  });
}
export default router;
