import { PublicReadStore } from '@dydxprotocol-indexer/postgres';
import WebSocket from 'ws';

export const PUBLIC_CHANNELS = ['naxa_spot_account', 'naxa_btc_account', 'naxa_projection_sync'];
export class PublicProjectionSubscriptions {
  private pending = new WeakMap<WebSocket, number>();
  private subscriptions = new Map<WebSocket, Map<string, { cancel:() => void }>>();
  public count(ws: WebSocket): number { return this.subscriptions.get(ws)?.size || 0; }
  public remove(ws: WebSocket): void {
    this.subscriptions.get(ws)?.forEach((s) => s.cancel());
    this.subscriptions.delete(ws);
  }

  public handle(ws: WebSocket, message: { type: string, channel?: string, id?: string }): boolean {
    if (!PUBLIC_CHANNELS.includes(message.channel || '')) return false;
    const key = JSON.stringify([message.channel, message.id]);
    const send = (value: unknown): void => {
      if (ws.readyState !== WebSocket.OPEN) return;
      const raw = JSON.stringify(value);
      const count = this.pending.get(ws) || 0;
      const oversized = Buffer.byteLength(raw) > 1024 * 1024;
      if (oversized || ws.bufferedAmount > 1024 * 1024 || count >= 128) {
        const error = oversized ? 'SNAPSHOT_LIMIT' : 'RESNAPSHOT_REQUIRED';
        this.remove(ws);
        ws.send(JSON.stringify({ type: 'error', error, resnapshotRequired: true }));
        ws.close(1013, error);
        return;
      }
      this.pending.set(ws, count + 1);
      ws.send(raw, () => this.pending.set(ws, Math.max(0, (this.pending.get(ws) || 1) - 1)));
    };
    let entries = this.subscriptions.get(ws);
    if (message.type === 'unsubscribe') {
      entries?.get(key)?.cancel(); entries?.delete(key);
      send({ type: 'unsubscribed', channel: message.channel, id: message.id }); return true;
    }
    if (message.type !== 'subscribe') { send({ type: 'error', error: 'INVALID_QUERY' }); return true; }
    if (!entries) {
      entries = new Map(); this.subscriptions.set(ws, entries);
      ws.once('close', () => this.remove(ws));
    }
    if (entries.has(key)) return true;
    if (entries.size >= 4) { send({ type: 'error', error: 'SUBSCRIPTION_LIMIT' }); return true; }
    let scope: PublicReadStore.Query;
    try {
      if (!message.id || message.id.length > 4096) throw Error('scope');
      scope = JSON.parse(message.id);
      if (Object.values(scope).some((v) => typeof v !== 'string')) throw Error('scope');
      let resource = 'accounts';
      if (message.channel === 'naxa_projection_sync') resource = 'sync';
      if (message.channel === 'naxa_btc_account') resource = 'btc/addresses';
      PublicReadStore.validateScope(resource, scope);
    } catch { send({ type: 'error', error: 'INVALID_QUERY' }); return true; }
    let closed = false; let busy = false; let previous = '';
    const cancel = (): void => { closed = true; clearInterval(timer); };
    const poll = async (): Promise<void> => {
      if (closed || busy) return;
      if (ws.readyState !== WebSocket.OPEN) { cancel(); entries!.delete(key); return; }
      busy = true;
      try {
        const snapshot = await PublicReadStore.readSnapshot('sync', scope);
        if (closed || ws.readyState !== WebSocket.OPEN) return;
        const fingerprint = JSON.stringify(snapshot);
        if (fingerprint !== previous) {
          const value = {
            type: previous ? 'channel_data' : 'subscribed',
            channel: message.channel,
            id: message.id,
            contents: { invalidated: true, resnapshotRequired: true, ...snapshot },
          };
          send(value);
          previous = fingerprint;
        }
      } catch {
        if (!closed) send({ type: 'error', error: 'PROJECTION_UNAVAILABLE', resnapshotRequired: true });
      } finally { busy = false; }
    };
    const timer = setInterval(() => { poll().catch(() => undefined); }, 1000);
    entries.set(key, { cancel }); poll().catch(() => undefined); return true;
  }
}
