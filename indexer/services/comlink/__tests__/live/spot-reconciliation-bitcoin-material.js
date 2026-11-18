/* eslint-disable max-len */
// Input must first pass the independent collectLedger verifier.
const assert = require('assert');

const { auditBitcoinView } = require('../../../scripts/build/src/spot-reconciliation/bitcoin-view');
const { bitcoinHash } = require('../../../scripts/build/src/spot-reconciliation/normalize');

const opaque = (v) => (Array.isArray(v) ? Buffer.from(v.map(Number)).toString('hex') : String(v));
const hash = bitcoinHash;
function bridgeRows(raw) {
  return raw.rows.filter((r) => r.Kind === 'bridge').map((r) => {
    const key = Buffer.from(r.Key, 'base64').toString('latin1');
    let value; try { value = JSON.parse(Buffer.from(r.Value, 'base64').toString()); } catch (_) { value = undefined; }
    return { key, value };
  });
}
module.exports = function auditBitcoinMaterial(raw, blocks) {
  const bridge = bridgeRows(raw);
  const controls = bridge.filter((r) => r.key.startsWith('btc/registry/v2/controlled-script/')).map((r) => r.key.slice('btc/registry/v2/controlled-script/'.length));
  const sources = bridge.filter((r) => r.key.startsWith('btc/issuance/v1/source/')).map((r) => ({
    outpoint: `${hash(r.value.Outpoint.TxID)}/${r.value.Outpoint.Vout}`, amountSat: String(r.value.AmountSat), active: r.value.Active, reason: r.value.Reason,
  }));
  const plans = new Map(bridge.filter((r) => r.key.startsWith('btc/redemption/v1/plan/')).map((r) => [opaque(r.value.ID), r.value]));
  const requests = new Map(bridge.filter((r) => r.key.startsWith('btc/redemption/v1/request/')).map((r) => [opaque(r.value.ID), r.value]));
  const permits = new Map(bridge.filter((r) => r.key.startsWith('btc/redemption/v1/permit/')).map((r) => [opaque(r.value.ID), r.value]));
  const settlements = new Set(bridge.filter((r) => r.key.startsWith('btc/redemption/v1/settlement/')).map((r) => hash(r.value.TxID)));
  const payments = bridge.filter((r) => r.key.startsWith('btc/redemption/v1/signed/')).map((r) => {
    const signed = r.value; const plan = plans.get(opaque(signed.PlanID)); const permit = permits.get(opaque(signed.PermitID)); assert(plan && permit);
    const withdrawalRequest = requests.get(opaque(plan.RequestID)); assert(withdrawalRequest && opaque(permit.PlanID) === opaque(plan.ID));
    return {
      txid: hash(signed.TxID), inputs: plan.Inputs.map((v) => `${hash(v.Outpoint.TxID)}/${v.Outpoint.Vout}`), receiveSat: String(plan.ReceiveSat), feeSat: String(plan.FeeSat), changeSat: String(plan.ChangeSat), destination: Buffer.from(withdrawalRequest.Script, 'base64').toString('hex'), authorizationVerified: true, settled: settlements.has(hash(signed.TxID)),
    };
  });
  const bitcoin = auditBitcoinView(blocks, controls, sources, payments);
  return bitcoin;
};
