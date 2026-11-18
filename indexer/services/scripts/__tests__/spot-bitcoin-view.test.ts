import { auditBitcoinView } from '../src/spot-reconciliation/bitcoin-view';

const script = `5120${'ab'.repeat(32)}`; const destination = `5120${'cd'.repeat(32)}`;
const txid = '11'.repeat(32); const payment = '22'.repeat(32);
const genesis = { height: '0', hash: 'aa'.repeat(32), tx: [{ txid, vin: [{ coinbase: '00' }], vout: [{ n: '0', value: '0.00010000', scriptPubKey: { hex: script } }] }] };
const paid = {
  height: '1', hash: 'bb'.repeat(32), previousblockhash: genesis.hash, tx: [{ txid: payment, vin: [{ txid, vout: '0' }], vout: [{ n: '0', value: '0.00002500', scriptPubKey: { hex: destination } }, { n: '1', value: '0.00007000', scriptPubKey: { hex: script } }] }],
};
const source = { outpoint: `${txid}/0`, amountSat: '10000', active: true };
const permit = {
  txid: payment, inputs: [source.outpoint], receiveSat: '2500', feeSat: '500', changeSat: '7000', destination, authorizationVerified: true, settled: false,
};
describe('T04 Bitcoin and book view reconciliation', () => {
  it('keeps unspent active reserve separate from unknown extra UTXOs', () => {
    expect(auditBitcoinView([genesis], [script], [source], []).activeCoreSat).toBe('10000');
  });
  it('explains a signed, paid but not settled input without inventing a deficit', () => {
    const result = auditBitcoinView([genesis, paid], [script], [source], [permit]);
    expect(result.inflightBookSat).toBe('10000'); expect(result.pendingChangeSat).toBe('7000'); expect(result.coreControlledSat).toBe('7000');
  });
  it('rejects unknown or unauthorized spending instead of accepting an arbitrary adjustment', () => {
    expect(() => auditBitcoinView([genesis, paid], [script], [source], [])).toThrow('UNEXPLAINED_SPEND');
    expect(() => auditBitcoinView([genesis, paid], [script], [source], [{ ...permit, authorizationVerified: false }])).toThrow('PAYMENT');
  });
  it('rejects a fee mismatch and a broken block prefix', () => {
    expect(() => auditBitcoinView([genesis, paid], [script], [source], [{ ...permit, feeSat: '501' }])).toThrow('PAYMENT');
    expect(() => auditBitcoinView([genesis, { ...paid, previousblockhash: '00'.repeat(32) }], [script], [source], [permit])).toThrow('BITCOIN_PREFIX');
  });
});
