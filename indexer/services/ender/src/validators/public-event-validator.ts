import { IndexerTendermintEvent, publicEventToJSON, isPublicEventSubtype } from '@dydxprotocol-indexer/v4-protos';

import { Handler } from '../handlers/handler';
import { PublicEventHandler } from '../handlers/public-event-handler';
import { EventMessage } from '../lib/types';
import { Validator } from './validator';

export class PublicEventValidator extends Validator<EventMessage> {
  public validate(): void {
    const e = this.block.events[this.blockEventIndex];
    if (!isPublicEventSubtype(e.subtype) || e.version !== 1) this.logAndThrowParseMessageError('Invalid public event version');
  }

  public getEventForBlockProcessor(): Promise<EventMessage> {
    const subtype = this.block.events[this.blockEventIndex].subtype;
    if (!isPublicEventSubtype(subtype)) throw new Error('Invalid public subtype');
    return Promise.resolve(publicEventToJSON(subtype, this.event));
  }

  public createHandlers(
    event: IndexerTendermintEvent, txId: number, received: string,
  ): Handler<EventMessage>[] {
    return [
      new PublicEventHandler(this.block, this.blockEventIndex, event, txId, this.event, received),
    ];
  }
}
