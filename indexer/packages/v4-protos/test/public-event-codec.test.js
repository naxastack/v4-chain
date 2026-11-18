const assert = require('assert');
const path = require('path');
const api = require(process.env.NAXA_PROTO_BUILD_DIR || path.join(__dirname, '../build'));
assert.equal(typeof api.decodePublicEvent, 'function');
const Long = require(require.resolve('long', { paths: [process.env.NAXA_PROTO_BUILD_DIR || path.join(__dirname, '../build')] }));
const amount = '9007199254740993';
const message = api.BusinessBalanceEventV1.fromPartial({account: {owner: 'owner', number: 1, accountType: 2, endpointKind: 'subaccount'}, assetId: 1, totalQuantums: amount, statefulReservedQuantums: '0', orderEpoch: Long.fromString('9007199254740995')});
const bytes = api.BusinessBalanceEventV1.encode(message).finish();
const decoded = api.decodePublicEvent('spot_balance', 1, bytes);
assert.equal(decoded.totalQuantums, amount);
assert.equal(decoded.orderEpoch.toString(), '9007199254740995');
for (const version of [0, 2]) assert.throws(() => api.decodePublicEvent('spot_balance', version, bytes));
assert.throws(() => api.decodePublicEvent('missing', 1, bytes));
assert.throws(() => api.decodePublicEvent('spot_balance', 1, Uint8Array.from([255])));
for (const invalid of ['', '01', '-1', '+1', '1e2']) { message.totalQuantums = invalid; assert.throws(() => api.decodePublicEvent('spot_balance', 1, api.BusinessBalanceEventV1.encode(message).finish())); }
const vector = require(path.resolve(__dirname, '../../../../protocol/indexer/eventcodec/testdata/go-ts-balance.json'));
const fromGo = api.decodePublicEvent(vector.subtype, vector.version, Buffer.from(vector.base64, 'base64'));
assert.equal(fromGo.totalQuantums, vector.total);
assert.equal(fromGo.orderEpoch.toString(), vector.epoch);

for (const account of [undefined, {owner:'owner',accountType:255,endpointKind:'subaccount'}, {owner:'owner',accountType:2,endpointKind:'bank'}]) {
 const invalid = api.BusinessBalanceEventV1.fromPartial({account, totalQuantums:'10',statefulReservedQuantums:'0'});
 assert.throws(() => api.decodePublicEvent('spot_balance',1,api.BusinessBalanceEventV1.encode(invalid).finish()));
}
for (const subtype of ['spot_account','spot_transfer','spot_order','spot_fill','spot_operation_skipped','btc_address','btc_deposit','btc_withdrawal']) assert.throws(() => api.decodePublicEvent(subtype,1,new Uint8Array()));

console.log('PUBLIC_EVENT_CODEC_PASS');
