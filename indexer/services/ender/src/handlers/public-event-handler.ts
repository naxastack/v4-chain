import { isPublicEventSubtype } from '@dydxprotocol-indexer/v4-protos';

import { ConsolidatedKafkaEvent, EventMessage } from '../lib/types';
import { Handler } from './handler';

export class PublicEventHandler extends Handler<EventMessage> {
  eventType = 'PublicEvent';
  public getParallelizationIds(): string[] {
    const ids = new Set<string>();
    const visit = (value: unknown): void => {
      const v = value as Record<string, unknown>;
      if (!v || typeof v !== 'object') return;
      if (v.owner && v.endpointKind === 'subaccount') ids.add(`spot:${v.owner}/${v.number}`);
      Object.values(v).forEach(visit);
    };
    visit(this.event);
    const subtype = this.indexerTendermintEvent.subtype;
    if (!isPublicEventSubtype(subtype)) throw new Error('Unknown public subtype');
    ids.add(`public:${subtype}`);
    return [...ids];
  }

  public internalHandle(): Promise<ConsolidatedKafkaEvent[]> { return Promise.resolve([]); }
}
