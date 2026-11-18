import { OrderId, OrderIdSDKType } from "./order";
import * as _m0 from "protobufjs/minimal";
import { Long, DeepPartial } from "../../helpers";
/** StatefulSpotReservation records the asset locked by one spot long-term order. */

export interface StatefulSpotReservation {
  /** OrderId identifies the stateful spot order that owns this reservation. */
  orderId?: OrderId;
  /** OutgoingAssetId identifies the asset whose available balance is reduced. */

  outgoingAssetId: number;
  /** ReservedQuantums is the remaining amount locked for this order. */

  reservedQuantums: Uint8Array;
  /** RemainingBaseQuantums is the unfilled base quantity used for recalculation. */

  remainingBaseQuantums: Long;
}
/** StatefulSpotReservation records the asset locked by one spot long-term order. */

export interface StatefulSpotReservationSDKType {
  /** OrderId identifies the stateful spot order that owns this reservation. */
  order_id?: OrderIdSDKType;
  /** OutgoingAssetId identifies the asset whose available balance is reduced. */

  outgoing_asset_id: number;
  /** ReservedQuantums is the remaining amount locked for this order. */

  reserved_quantums: Uint8Array;
  /** RemainingBaseQuantums is the unfilled base quantity used for recalculation. */

  remaining_base_quantums: Long;
}

function createBaseStatefulSpotReservation(): StatefulSpotReservation {
  return {
    orderId: undefined,
    outgoingAssetId: 0,
    reservedQuantums: new Uint8Array(),
    remainingBaseQuantums: Long.UZERO
  };
}

export const StatefulSpotReservation = {
  encode(message: StatefulSpotReservation, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.orderId !== undefined) {
      OrderId.encode(message.orderId, writer.uint32(10).fork()).ldelim();
    }

    if (message.outgoingAssetId !== 0) {
      writer.uint32(16).uint32(message.outgoingAssetId);
    }

    if (message.reservedQuantums.length !== 0) {
      writer.uint32(26).bytes(message.reservedQuantums);
    }

    if (!message.remainingBaseQuantums.isZero()) {
      writer.uint32(32).uint64(message.remainingBaseQuantums);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): StatefulSpotReservation {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseStatefulSpotReservation();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.orderId = OrderId.decode(reader, reader.uint32());
          break;

        case 2:
          message.outgoingAssetId = reader.uint32();
          break;

        case 3:
          message.reservedQuantums = reader.bytes();
          break;

        case 4:
          message.remainingBaseQuantums = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<StatefulSpotReservation>): StatefulSpotReservation {
    const message = createBaseStatefulSpotReservation();
    message.orderId = object.orderId !== undefined && object.orderId !== null ? OrderId.fromPartial(object.orderId) : undefined;
    message.outgoingAssetId = object.outgoingAssetId ?? 0;
    message.reservedQuantums = object.reservedQuantums ?? new Uint8Array();
    message.remainingBaseQuantums = object.remainingBaseQuantums !== undefined && object.remainingBaseQuantums !== null ? Long.fromValue(object.remainingBaseQuantums) : Long.UZERO;
    return message;
  }

};