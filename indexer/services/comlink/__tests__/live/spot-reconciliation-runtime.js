/* eslint-disable no-console, max-len, global-require, import/no-dynamic-require */
const assert = require('assert');
const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '../../../scripts/build/src/spot-reconciliation');
const {
  collectProjection, collectHttpPages, collectLedger, readHTTP, projectionKeys,
} = require(path.join(root, 'collect'));
const { referenceProjection } = require(path.join(root, 'reference'));
const { compareSets, compareAccounting } = require(path.join(root, 'compare'));
const { normalizeRow } = require(path.join(root, 'normalize'));
const auditBitcoinMaterial = require('./spot-reconciliation-bitcoin-material');

const { awaitCheckpoint, writeAtomic, assertCheckpointMessage } = require(path.join(root, 'watermark'));
function rows(raw, kind) { return raw.rows.filter((r) => r.Kind === kind).map((r) => r.Value); }
module.exports = function createRuntime(ctx) {
  let sequence = ''; const reports = []; let peakRss = 0;
  const dir = path.join(ctx.work, 't04');
  const measure = setInterval(() => { peakRss = Math.max(peakRss, process.memoryUsage().rss); if (peakRss > 768 * 1024 * 1024) throw Error('T04 RSS budget'); }, 1000);
  measure.unref();
  async function capture(request) {
    const started = Date.now();
    await ctx.waitHeight(request.minHeight);
    await ctx.recovery.stopRecoveryLoop(); await ctx.kafka.stopConsumer(); await ctx.recovery.stopRecoveryLoop();
    const state = (await ctx.sql('select * from indexer_sync_state where id=1'))[0];
    const H = String(state.projectedHeight); assert(BigInt(H) >= BigInt(request.minHeight));
    const out = path.join(ctx.E, 'checkpoints', `${request.sequence}-${request.label}`); fs.mkdirSync(out, { recursive: true });
    const save = (name, value) => writeAtomic(path.join(out, `${name}.json.txt`), value);
    writeAtomic(path.join(dir, `projection-ack-${request.sequence}.json`), { runId: ctx.cfg.chain, sequence: request.sequence, height: H });
    try {
      const material = await awaitCheckpoint(path.join(dir, `node-material-ready-${request.sequence}.json`), ctx.cfg.chain, request.sequence);
      assertCheckpointMessage(material, ctx.cfg.chain, request.sequence, H);
      const raw = collectLedger(process.env.NAXA_NODE_BIN, material.ledgerFile);
      assert.equal(String(raw.header.Height), H); assert.equal(raw.header.ChainID, ctx.cfg.chain);
      const recordBytes = fs.readFileSync(ctx.cfg.records);
      const records = recordBytes.toString().trim().split('\n').map(JSON.parse);
      const checkpoint = records.find((r) => String(r.height) === H); assert(checkpoint);
      assert.equal(checkpoint.blockHash.toLowerCase(), material.blockHashH.toLowerCase());
      const columns = await ctx.sql('SELECT table_name,column_name FROM information_schema.columns WHERE table_schema=\'public\' ORDER BY ordinal_position');
      const schema = Object.fromEntries(Object.keys(projectionKeys).map((table) => [table, columns.filter((r) => r.table_name === table).map((r) => r.column_name)]));
      const expected = referenceProjection(records, ctx.cfg.chain, H, schema);
      const actual = await collectProjection(H);
      save('projection-snapshot', actual); save('reference-snapshot', expected);
      const differences = Object.fromEntries(Object.entries(projectionKeys).map(([table, keys]) => [table, compareSets(expected[table], actual.tables[table], keys)]));
      save('projection-differences', differences);
      assert(Object.values(differences).every((r) => r.status === 'PASS'), '15-table reference mismatch');
      const accounts = material.accountPages.flatMap((p) => p.subaccount || []);
      const current = new Map(accounts.map((a) => [`${a.id.owner}/${a.id.number || 0}`, a]));
      for (const a of expected.spot_accounts) {
        if (a.transition === 'removed') continue;
        const node = current.get(`${a.owner}/${a.number}`); assert(node, 'node account missing');
        const type = { ACCOUNT_TYPE_SPOT: '2', ACCOUNT_TYPE_FUNDING: '3', ACCOUNT_TYPE_PERPETUAL: '1' }[(node.account_type || node.accountType)] || String(node.account_type || node.accountType);
        assert.equal(type, a.accountType);
      }
      for (const position of expected.spot_asset_positions) {
        const a = current.get(`${position.owner}/${position.number}`);
        const p = (a?.asset_positions || a?.assetPositions || []).find((v) => String(v.asset_id || v.assetId || 0) === position.assetId);
        assert.equal(p?.quantums || '0', position.totalQuantums);
        assert.equal(p?.stateful_reserved_quantums || p?.statefulReservedQuantums || '0', position.statefulReservedQuantums);
        const epoch = material.epochs[`${position.owner}/${position.number}/${position.assetId}`];
        if (epoch) assert.equal(epoch.epoch || '0', position.orderEpoch);
        else assert.fail('missing fixed-height epoch query');
      }
      const nodeAssets = material.assets.asset || material.assets.assets;
      assert(Array.isArray(nodeAssets), 'fixed-height asset directory missing');
      assert.deepStrictEqual(nodeAssets.map((a) => String(a.id || '0')).sort(), Object.keys(raw.header.Assets).sort());
      for (const asset of nodeAssets) {
        assert.equal(asset.denom, raw.header.Assets[String(asset.id || '0')]);
        assert.equal(String(asset.atomic_resolution || asset.atomicResolution || '0'), String(asset.denom_exponent || asset.denomExponent || '0'), 'isolated raw-ledger audit requires 1:1 quantums/denom');
      }
      const orderKey = (r) => `${r.owner}/${r.number}/${r.clientId}/${r.clobPairId}/${r.orderFlags}`;
      const nodeKeys = new Set(Object.keys(material.orderViews));
      for (const [key, view] of Object.entries(material.orderViews)) {
        const row = expected.spot_orders.find((r) => orderKey(r) === key); assert(row && row.transition !== 'removed', 'node active order absent from projection');
        const order = (view.order_placement || view.orderPlacement)?.order; assert(order, 'node placement unavailable');
        assert.equal(String(order.quantums), row.quantums); assert.equal(String(order.subticks), row.subticks); assert.equal(String(view.fill_amount || view.fillAmount || '0'), row.totalFilled);
      }
      for (const row of expected.spot_orders) if (row.transition !== 'removed' && BigInt(row.remainingQuantums || '0') > 0n) assert(nodeKeys.has(orderKey(row)), 'projected active order missing from node');
      const report = raw.report; const bank = rows(raw, 'bank'); const positions = rows(raw, 'position');
      const denom = raw.header.Denom;
      compareAccounting({
        reserve: String(report.ReserveSat), supply: String(report.SupplySat), unissued: String(report.UnissuedSat), deficit: String(report.DeficitSat), grossIssued: String(report.GrossIssuedSat), burned: String(report.BurnedSat), paused: report.Paused, locked: String(report.LockedSat), escrow: bank.find((b) => b.Address === raw.header.Escrow && b.Denom === denom)?.Amount || '0', banks: bank.filter((b) => b.Denom === denom).map((b) => b.Amount), positions: positions.filter((p) => raw.header.Assets[p.AssetID] === denom).map((p) => p.Amount), pool: bank.find((b) => b.Address === raw.header.Pool && b.Denom === denom)?.Amount || '0',
      });
      const summary = expected.btc_bridge_summary_current[0];
      if (summary) for (const [column, field] of [['reserveSat', 'ReserveSat'], ['supplySat', 'SupplySat'], ['unissuedSat', 'UnissuedSat'], ['deficitSat', 'DeficitSat'], ['lockedSat', 'LockedSat']]) assert.equal(summary[column], String(report[field]), `summary ${column}`);
      else assert.equal(String(report.SupplySat), '0');
      assert.equal(expected.btc_withdrawal_events.reduce((sum, r) => sum + BigInt(r.burnDeltaSat || '0'), 0n).toString(), String(report.BurnedSat));
      const helper = path.resolve(__dirname, '../../../scripts/scripts/bitcoin-audit-json.py');
      const blocks = JSON.parse(execFileSync('python3', [helper, '--stdin'], {
        input: fs.readFileSync(material.coreBlocksFile), encoding: 'utf8', maxBuffer: 128 * 1024 * 1024, timeout: 30000,
      }));
      assert.equal(blocks[0].hash, raw.header.Genesis); assert.equal(blocks[blocks.length - 1].hash, raw.header.TipHash);
      const bitcoin = auditBitcoinMaterial(raw, blocks);
      assert.equal(bitcoin.bookReserveSat, String(report.ReserveSat)); save('bitcoin-view', bitcoin);
      const httpReports = []; const httpPages = [];
      const check = async (resource, scope, table, expectedRows) => {
        let e = expectedRows;
        if (table === 'spot_orders') {
          e = e.map((r) => (r.snapshotAvailable ? r : {
            ...r, quantums: null, subticks: null, totalFilled: null, remainingQuantums: null,
          }));
        }
        const actualRows = await collectHttpPages(ctx.base, resource, { chainId: ctx.cfg.chain, ...scope }, H, (page) => {
          httpPages.push(page); save('http-pages', httpPages);
        });
        const compared = compareSets(e, actualRows, projectionKeys[table]);
        httpReports.push({
          resource, scope, height: H, ...compared,
        });
        assert.equal(compared.count, '0', `HTTP ${resource}`);
      };
      const refs = new Map();
      for (const a of accounts) refs.set(`${a.id.owner}/${a.id.number || 0}`, { owner: a.id.owner, number: String(a.id.number || 0) });
      for (const a of expected.spot_accounts) refs.set(`${a.owner}/${a.number}`, { owner: a.owner, number: a.number });
      for (const r of expected.spot_transfers) for (const a of [r.sender, r.recipient]) refs.set(`${a.owner}/${a.number}`, { owner: a.owner, number: String(a.number) });
      for (const scope of refs.values()) {
        for (const [resource, table] of [['accounts', 'spot_accounts'], ['balances', 'spot_asset_positions'], ['orders', 'spot_orders'], ['operation-skips', 'spot_operation_skips']]) await check(resource, scope, table, expected[table].filter((r) => r.owner === scope.owner && r.number === scope.number));
        await check('transfers', scope, 'spot_transfers', expected.spot_transfers.filter((r) => [r.sender, r.recipient].some((a) => a.owner === scope.owner && String(a.number) === scope.number)));
      }
      for (const owner of new Set([...refs.values()].map((v) => v.owner).concat(expected.btc_addresses.map((r) => r.owner)))) await check('btc/addresses', { owner }, 'btc_addresses', expected.btc_addresses.filter((r) => r.owner === owner));
      for (const r of expected.btc_deposits) {
        const scope = { genesisHash: r.genesisHash, txid: r.txid, vout: r.vout };
        await check('btc/deposits', scope, 'btc_deposits', [r]);
        await check('btc/deposits', { ...scope, view: 'events' }, 'btc_deposit_events', expected.btc_deposit_events.filter((e) => e.genesisHash === r.genesisHash && e.txid === r.txid && e.vout === r.vout));
      }
      for (const r of expected.btc_withdrawals) {
        await check('btc/withdrawals', { requestId: r.requestId }, 'btc_withdrawals', [r]);
        await check('btc/withdrawals', { requestId: r.requestId, view: 'events' }, 'btc_withdrawal_events', expected.btc_withdrawal_events.filter((e) => e.requestId === r.requestId));
      }
      await check('fills', { clobPairId: '100' }, 'spot_fills', expected.spot_fills.filter((r) => String(r.makerOrder.clobPairId) === '100'));
      const catalog = await readHTTP(`${ctx.base}/v4/spot/catalog?${new URLSearchParams({ chainId: ctx.cfg.chain, clobPairId: '100', targetHeight: H })}`);
      assert.equal(catalog.status, 200); assert.equal(catalog.body.sync.projectedHeight, H); assert(catalog.body.data.genesis.available); save('catalog', catalog.body);
      const directory = JSON.parse(execFileSync('python3', ['-B', path.join(__dirname, 'spot-reconciliation-directory.py'), '--stdin'], {
        input: JSON.stringify({ genesis: fs.readFileSync(path.join(ctx.E, 'actual-genesis.json.txt'), 'utf8'), material, catalog: catalog.body }), encoding: 'utf8', timeout: 5000, maxBuffer: 1024 * 1024,
      }));
      assert.equal(directory.status, 'PASS'); save('node-market', material.market); save('directory-comparison', directory);
      save('http-comparisons', httpReports);
      const proof = {
        label: request.label, sequence: request.sequence, height: H, blockHashH: material.blockHashH, appHashH: raw.header.AppHash, bitcoinHeight: String(raw.header.TipHeight), bitcoinHash: raw.header.TipHash, tableRows: Object.fromEntries(Object.entries(expected).map(([k, v]) => [k, String(v.length)])), report: normalizeRow(report), seconds: (Date.now() - started) / 1000, peakRss,
      };
      fs.copyFileSync(material.ledgerFile, path.join(out, 'raw-ledger.jsonl.txt'));
      fs.copyFileSync(material.coreBlocksFile, path.join(out, 'core-blocks.json.txt')); save('node-material', { ...material, ledgerFile: 'raw-ledger.jsonl.txt', coreBlocksFile: 'core-blocks.json.txt' }); save('fixed-watermark', proof); reports.push(proof);
      writeAtomic(path.join(dir, `capture-complete-${request.sequence}.json`), {
        runId: ctx.cfg.chain, sequence: request.sequence, height: H, status: 'PASS',
      });
      const resume = await awaitCheckpoint(path.join(dir, `resume-${request.sequence}.json`), ctx.cfg.chain, request.sequence); assertCheckpointMessage(resume, ctx.cfg.chain, request.sequence, H);
      await ctx.connection.connect(); await ctx.kafka.startConsumer();
      sequence = request.sequence;
    } catch (error) {
      writeAtomic(path.join(dir, `capture-complete-${request.sequence}.json`), {
        runId: ctx.cfg.chain, sequence: request.sequence, height: H, status: 'FAIL', error: error.message,
      });
      throw error;
    }
  }
  return {
    async tick() {
      const requestFile = path.join(dir, 'request.json');
      if (!fs.existsSync(requestFile)) return;
      const request = JSON.parse(fs.readFileSync(requestFile));
      assert.equal(request.runId, ctx.cfg.chain);
      if (request.sequence !== sequence) await capture(request);
    },
    finish() {
      clearInterval(measure);
      assert(reports.length >= 8, 'required fixed checkpoints absent');
      for (const label of ['empty', 'deposit-shallow', 'deposit-credited', 'deposit-duplicate', 'deposit-kplus', 'trade', 'signed', 'shallow', 'settled-0', 'settled-1', 'displaced', 'restored']) assert(reports.some((r) => r.label === label), `checkpoint ${label} missing`);
      writeAtomic(path.join(ctx.E, 'new-chain-fixed-checkpoints.json.txt'), {
        exit: 0, reports, peakRss, source: 'new three-validator chain, fixed H/B; not historical replay',
      });
    },
  };
};
