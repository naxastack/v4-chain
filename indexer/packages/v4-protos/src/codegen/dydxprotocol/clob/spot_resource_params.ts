import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/** SpotResourceParams defines consensus limits for spot order lifecycle work. */

export interface SpotResourceParams {
  /** Maximum active spot long-term orders owned by one subaccount. */
  maxSpotStatefulOrdersPerSubaccount: number;
  /** Maximum spot orders released by the delisting scheduler per block. */

  maxSpotDelistOrdersPerBlock: number;
  /** Maximum Spot pairs advanced by asset lifecycle tasks in one block. */

  maxAssetLifecyclePairsPerBlock: number;
}
/** SpotResourceParams defines consensus limits for spot order lifecycle work. */

export interface SpotResourceParamsSDKType {
  /** Maximum active spot long-term orders owned by one subaccount. */
  max_spot_stateful_orders_per_subaccount: number;
  /** Maximum spot orders released by the delisting scheduler per block. */

  max_spot_delist_orders_per_block: number;
  /** Maximum Spot pairs advanced by asset lifecycle tasks in one block. */

  max_asset_lifecycle_pairs_per_block: number;
}

function createBaseSpotResourceParams(): SpotResourceParams {
  return {
    maxSpotStatefulOrdersPerSubaccount: 0,
    maxSpotDelistOrdersPerBlock: 0,
    maxAssetLifecyclePairsPerBlock: 0
  };
}

export const SpotResourceParams = {
  encode(message: SpotResourceParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.maxSpotStatefulOrdersPerSubaccount !== 0) {
      writer.uint32(8).uint32(message.maxSpotStatefulOrdersPerSubaccount);
    }

    if (message.maxSpotDelistOrdersPerBlock !== 0) {
      writer.uint32(16).uint32(message.maxSpotDelistOrdersPerBlock);
    }

    if (message.maxAssetLifecyclePairsPerBlock !== 0) {
      writer.uint32(24).uint32(message.maxAssetLifecyclePairsPerBlock);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotResourceParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotResourceParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.maxSpotStatefulOrdersPerSubaccount = reader.uint32();
          break;

        case 2:
          message.maxSpotDelistOrdersPerBlock = reader.uint32();
          break;

        case 3:
          message.maxAssetLifecyclePairsPerBlock = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotResourceParams>): SpotResourceParams {
    const message = createBaseSpotResourceParams();
    message.maxSpotStatefulOrdersPerSubaccount = object.maxSpotStatefulOrdersPerSubaccount ?? 0;
    message.maxSpotDelistOrdersPerBlock = object.maxSpotDelistOrdersPerBlock ?? 0;
    message.maxAssetLifecyclePairsPerBlock = object.maxAssetLifecyclePairsPerBlock ?? 0;
    return message;
  }

};