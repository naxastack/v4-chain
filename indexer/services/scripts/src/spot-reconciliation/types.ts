export type Row = Record<string, unknown>;
export class AuditError extends Error {
  constructor(public code: string, message: string, public exitCode = 1) { super(message); }
}
export type Watermark = { chainId: string, height: string, blockHashH: string, appHashH: string,
  bitcoinGenesis: string, bitcoinHeight: string, bitcoinBlockHash: string, };
export type Difference = { kind: string, key: string, expected?: unknown, actual?: unknown };
export type AuditReport = { status: string, count: string, differences: Difference[] };
export type Accounting = { reserve: string, supply: string, unissued: string, deficit: string,
  grossIssued: string, burned: string, paused: boolean, locked: string,
  escrow: string, banks: string[], positions: string[], pool: string, };
