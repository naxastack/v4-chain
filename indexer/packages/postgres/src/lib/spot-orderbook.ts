import { createHash } from 'crypto';
import { unsigned, timestamp } from './spot-market-math';
export type BookOrder = {
    id: string;
    side: string;
    quantums: string;
    subticks: string;
    totalFilled: string;
    goodTilBlock: string;
    goodTilBlockTime: string;
};
export type BookRecord = {
    chainId: string;
    publisherId: string;
    clobPairId: string;
    version: string;
    sourceEpoch: string;
    sequence: string;
    kind: string;
    committedHeight: string;
    blockTime: string;
    publishedAt?: string;
    snapshotId?: string;
    count?: string;
    digest?: string;
    raw?: Buffer;
    update?: {
        kind: string;
        order?: BookOrder;
        id?: string;
        oldId?: string;
        totalFilled?: string;
    };
};
export class SpotBook {
    public state: any = { status: 'waiting_snapshot', orders: {}, sequence: '0', sourceEpoch: '', seenAt: 0, committedHeight: '0' };
    constructor(public identity: {
        chainId: string;
        publisherId: string;
        clobPairId: string;
    }, state?: any) { if (state)
        this.state = JSON.parse(JSON.stringify(state)); }
    private invalidate(): void { this.state.status = 'waiting_snapshot'; delete this.state.candidate; }
    public ingest(r: BookRecord): void {
        for (const key of ['chainId', 'publisherId', 'clobPairId'] as const)
            if (r[key] !== this.identity[key]) {
                this.invalidate();
                throw Error('UNVERIFIED_SOURCE');
            }
        if (r.version !== '1' || !r.sourceEpoch || r.sourceEpoch.length > 128 || !['delta', 'snapshot_begin', 'snapshot_order', 'snapshot_end', 'heartbeat'].includes(r.kind)) {
            this.invalidate();
            throw Error('INVALID_SOURCE_FRAME');
        }
        const seq = unsigned(r.sequence), height = unsigned(r.committedHeight);
        timestamp(r.blockTime);
        if ((r.raw?.length || 0) > 4 * 1024 * 1024) {
            this.invalidate();
            throw Error('RESOURCE_LIMIT');
        }
        const fingerprint = createHash('sha256').update(JSON.stringify({ ...r, raw: r.raw?.toString('hex') })).digest('hex');
        if (this.state.sourceEpoch !== r.sourceEpoch) {
            this.invalidate();
            this.state.sourceEpoch = r.sourceEpoch;
            this.state.sequence = '0';
            this.state.orders = {};
            this.state.committedHeight = '0';
        }
        const old = BigInt(this.state.sequence);
        if (seq <= old) {
            if (seq === old && this.state.fingerprint === fingerprint)
                return;
            this.invalidate();
            return;
        }
        if (seq !== old + 1n)
            this.invalidate();
        if (height < BigInt(this.state.committedHeight)) {
            this.invalidate();
            throw Error('SOURCE_HEIGHT_REGRESSION');
        }
        this.state.sequence = r.sequence;
        this.state.fingerprint = fingerprint;
        this.state.committedHeight = r.committedHeight;
        this.state.blockTime = r.blockTime;
        this.state.seenAt = r.publishedAt ? timestamp(r.publishedAt) : Date.now();
        if (this.state.seenAt > Date.now() + 5000) {
            this.invalidate();
            throw Error('SOURCE_CLOCK_SKEW');
        }
        try {
            if (r.kind === 'snapshot_begin') {
                this.invalidate();
                const count = unsigned(r.count || '');
                if (count > 8192n || !r.snapshotId || r.snapshotId.length > 256 || !/^[a-f0-9]{64}$/.test(r.digest || ''))
                    throw Error('INVALID_SNAPSHOT');
                this.state.status = 'rebuilding';
                this.state.candidate = { snapshotId: r.snapshotId, count: r.count, digest: r.digest, orders: {}, raws: [], bytes: 0 };
            }
            else if (r.kind === 'snapshot_order') {
                const c = this.state.candidate;
                if (!c || c.snapshotId !== r.snapshotId || c.count !== r.count || c.digest !== r.digest) {
                    this.invalidate();
                    return;
                }
                if (!r.raw || !r.update || c.raws.length >= 8192)
                    throw Error('INVALID_SNAPSHOT');
                c.bytes += r.raw.length;
                if (c.bytes > 4 * 1024 * 1024)
                    throw Error('RESOURCE_LIMIT');
                c.raws.push(r.raw.toString('hex'));
                this.apply(c.orders, r.update);
            }
            else if (r.kind === 'snapshot_end') {
                const c = this.state.candidate;
                if (!c || c.snapshotId !== r.snapshotId || c.count !== r.count || c.digest !== r.digest || BigInt(c.raws.length) !== BigInt(c.count)) {
                    this.invalidate();
                    return;
                }
                const hash = createHash('sha256');
                for (const hex of c.raws) {
                    const bytes = Buffer.from(hex, 'hex'), size = Buffer.alloc(4);
                    size.writeUInt32BE(bytes.length);
                    hash.update(size).update(bytes);
                }
                if (hash.digest('hex') !== c.digest) {
                    this.invalidate();
                    return;
                }
                this.state.orders = c.orders;
                this.state.snapshotId = c.snapshotId;
                this.state.status = 'ready';
                delete this.state.candidate;
            }
            else if (r.kind === 'delta' && this.state.status === 'ready') {
                if (!r.update)
                    throw Error('INVALID_UPDATE');
                this.apply(this.state.orders, r.update);
            }
            this.expire();
            if (Buffer.byteLength(JSON.stringify(this.state)) > 64 * 1024 * 1024)
                throw Error('RESOURCE_LIMIT');
        }
        catch (e) {
            this.invalidate();
            throw e;
        }
    }
    private apply(orders: Record<string, BookOrder>, u: NonNullable<BookRecord['update']>): void {
        if (u.kind === 'replace') {
            if (!u.oldId)
                throw Error('INVALID_UPDATE');
            delete orders[u.oldId];
            this.apply(orders, { kind: 'place', order: u.order });
            return;
        }
        if (u.kind === 'place') {
            const o = u.order;
            if (!o || !o.id || o.id.length > 1024 || !/^[a-zA-Z0-9]{1,128}\/[0-9]+\/[0-9]+\/[0-9]+\/[0-9]+$/.test(o.id) || !['1', '2'].includes(o.side))
                throw Error('INVALID_ORDER');
            for (const k of ['quantums', 'subticks', 'totalFilled', 'goodTilBlock', 'goodTilBlockTime'] as const)
                unsigned(o[k]);
            if (unsigned(o.totalFilled) > unsigned(o.quantums) || unsigned(o.quantums) === 0n)
                throw Error('INVALID_ORDER');
            if (!orders[o.id] && Object.keys(orders).length >= 4096)
                throw Error('RESOURCE_LIMIT');
            orders[o.id] = { ...o };
        }
        else if (u.kind === 'remove') {
            if (u.id)
                delete orders[u.id];
        }
        else if (u.kind === 'update') {
            if (!u.id)
                throw Error('INVALID_UPDATE');
            const n = unsigned(u.totalFilled || ''), o = orders[u.id];
            if (!o)
                return;
            if (n > unsigned(o.quantums))
                throw Error('INVALID_FILL');
            o.totalFilled = n.toString();
        }
        else
            throw Error('INVALID_UPDATE');
    }
    private expire(): void {
        const height = BigInt(this.state.committedHeight), now = BigInt(Math.floor(timestamp(this.state.blockTime) / 1000));
        for (const [id, o] of Object.entries(this.state.orders) as [
            string,
            BookOrder
        ][]) {
            if (BigInt(o.quantums) === BigInt(o.totalFilled) || (o.goodTilBlock !== '0' && BigInt(o.goodTilBlock) < height) || (o.goodTilBlockTime !== '0' && BigInt(o.goodTilBlockTime) <= now))
                delete this.state.orders[id];
        }
    }
    public snapshot(now = Date.now(), limit = 50): any {
        if (!Number.isInteger(limit) || limit < 1 || limit > 100)
            throw Error('INVALID_QUERY');
        if (this.state.status !== 'ready')
            throw Error('BOOK_SYNCING');
        if (now - this.state.seenAt > 15000)
            throw Error('BOOK_STALE');
        const levels: {
            [side: string]: Map<string, bigint>;
        } = { '1': new Map(), '2': new Map() };
        for (const o of Object.values(this.state.orders) as BookOrder[]) {
            const n = BigInt(o.quantums) - BigInt(o.totalFilled), m = levels[o.side];
            m.set(o.subticks, (m.get(o.subticks) || 0n) + n);
        }
        const side = (id: string) => [...levels[id]].sort((a, b) => BigInt(a[0]) < BigInt(b[0]) ? (id === '1' ? 1 : -1) : BigInt(a[0]) > BigInt(b[0]) ? (id === '1' ? -1 : 1) : 0).slice(0, limit).map(([subticks, n]) => ({ subticks, quantums: n.toString() }));
        return { ...this.identity, status: 'ready', asOf: { sourceEpoch: this.state.sourceEpoch, snapshotId: this.state.snapshotId, sequence: this.state.sequence, committedHeight: this.state.committedHeight, heartbeatAt: new Date(this.state.seenAt).toISOString() }, bids: side('1'), asks: side('2'), truncated: levels['1'].size > limit || levels['2'].size > limit, limitations: ['single_node_best_effort', 'not_a_global_funds_lock'] };
    }
}
