import { amountSat } from './collect';
import { parseInteger } from './normalize';
import { AuditError, Row } from './types';

export function auditBitcoinView(
  blocks: Row[], scripts: string[], sources: Row[], payments: Row[],
): Row {
  const controlled = new Set(scripts.map((s) => s.toLowerCase()));
  const outputs = new Map<string, Row>();
  const utxos = new Map<string, Row>();
  const spent = new Map<string, string>();
  const transactions = new Map<string, Row>();
  if (!blocks.length || blocks.length > 1001) throw new AuditError('BITCOIN_PREFIX', 'BITCOIN_PREFIX: block budget');
  for (let i = 0; i < blocks.length; i += 1) {
    const block = blocks[i];
    if (String(block.height) !== String(i) || (i > 0 && block.previousblockhash !== blocks[i - 1].hash)) throw new AuditError('BITCOIN_PREFIX', 'BITCOIN_PREFIX: broken chain');
    for (const tx of block.tx as Row[]) {
      const txid = String(tx.txid);
      if (!/^[a-f0-9]{64}$/.test(txid) || transactions.has(txid)) throw new AuditError('BITCOIN_PREFIX', 'BITCOIN_PREFIX: duplicate transaction');
      transactions.set(txid, tx);
      for (const input of tx.vin as Row[]) {
        if (input.coinbase !== undefined) continue;
        const key = `${input.txid}/${input.vout}`;
        if (spent.has(key)) throw new AuditError('BITCOIN_PREFIX', 'BITCOIN_PREFIX: repeated spend');
        spent.set(key, txid); utxos.delete(key);
      }
      for (const output of tx.vout as Row[]) {
        const key = `${txid}/${output.n}`;
        const script = String((output.scriptPubKey as Row).hex).toLowerCase();
        const record = {
          outpoint: key, script, amountSat: amountSat(String(output.value)), height: String(i),
        };
        outputs.set(key, record);
        if (controlled.has(script)) utxos.set(key, record);
      }
    }
  }
  const authorized = new Map<string, Row>(); const pendingChanges = new Set<string>();
  for (const payment of payments) {
    if (payment.authorizationVerified !== true) throw new AuditError('PAYMENT', 'PAYMENT: unverified authorization');
    const txid = String(payment.txid); const tx = transactions.get(txid);
    if (!tx) continue;
    const inputs = payment.inputs as string[];
    const actual = (tx.vin as Row[]).map((v) => `${v.txid}/${v.vout}`);
    if (JSON.stringify([...actual].sort()) !== JSON.stringify([...inputs].sort())) throw new AuditError('PAYMENT', 'PAYMENT: input mismatch');
    const total = inputs.reduce((sum, key) => {
      const output = outputs.get(key);
      if (!output || !controlled.has(String(output.script))) throw new AuditError('PAYMENT', 'PAYMENT: input source absent');
      return sum + parseInteger(output.amountSat);
    }, 0n);
    const receive = parseInteger(payment.receiveSat);
    const fee = parseInteger(payment.feeSat);
    const change = parseInteger(payment.changeSat);
    const vouts = tx.vout as Row[];
    if (total !== receive + fee + change || vouts.length !== (change > 0n ? 2 : 1) || amountSat(String(vouts[0].value)) !== receive.toString() || (vouts[0].scriptPubKey as Row).hex !== payment.destination) throw new AuditError('PAYMENT', 'PAYMENT: output or fee mismatch');
    if (change > 0n) {
      const vout = vouts[1];
      if (amountSat(String(vout.value)) !== change.toString() || !controlled.has(String((vout.scriptPubKey as Row).hex))) throw new AuditError('PAYMENT', 'PAYMENT: uncontrolled change');
      if (!payment.settled) pendingChanges.add(`${txid}/${vout.n}`);
    }
    for (const key of inputs) authorized.set(key, payment);
  }
  let activeCoreSat = 0n; let inflightBookSat = 0n; let bookReserveSat = 0n;
  const activeKeys = new Set<string>(); const adjustments: Row[] = [];
  for (const source of sources) {
    if (!source.active) continue;
    const key = String(source.outpoint); const amount = parseInteger(source.amountSat);
    if (activeKeys.has(key)) throw new AuditError('SOURCE', 'SOURCE: duplicate active reserve');
    activeKeys.add(key); bookReserveSat += amount;
    const output = utxos.get(key);
    if (output) {
      if (output.amountSat !== amount.toString()) throw new AuditError('SOURCE', 'SOURCE: reserve amount differs');
      activeCoreSat += amount;
    } else {
      const payment = authorized.get(key);
      if (!payment || payment.settled || spent.get(key) !== payment.txid) throw new AuditError('UNEXPLAINED_SPEND', `UNEXPLAINED_SPEND: ${key}`);
      inflightBookSat += amount; adjustments.push({
        kind: 'authorized_unsettled_input', outpoint: key, amountSat: amount.toString(), txid: payment.txid,
      });
    }
  }
  let coreControlledSat = 0n; let pendingChangeSat = 0n; let nonReserveSat = 0n;
  const nonReserve: Row[] = [];
  for (const [key, output] of utxos) {
    const amount = parseInteger(output.amountSat); coreControlledSat += amount;
    if (activeKeys.has(key)) continue;
    if (pendingChanges.has(key)) pendingChangeSat += amount;
    else nonReserveSat += amount;
    nonReserve.push({ ...output, reason: pendingChanges.has(key) ? 'authorized_pending_change' : 'not_active_in_committed_book' });
  }
  if (bookReserveSat !== activeCoreSat + inflightBookSat || coreControlledSat !== activeCoreSat + pendingChangeSat + nonReserveSat) throw new AuditError('CORE', 'CORE: incomplete reconciliation');
  return {
    bookReserveSat: bookReserveSat.toString(),
    activeCoreSat: activeCoreSat.toString(),
    inflightBookSat: inflightBookSat.toString(),
    coreControlledSat: coreControlledSat.toString(),
    pendingChangeSat: pendingChangeSat.toString(),
    nonReserveSat: nonReserveSat.toString(),
    adjustments,
    nonReserve,
    utxoCount: String(utxos.size),
    tipHash: blocks[blocks.length - 1].hash,
  };
}
