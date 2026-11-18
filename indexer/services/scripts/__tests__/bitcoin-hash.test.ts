import { bitcoinHash } from '../src/spot-reconciliation/normalize';

const encoded = 'etHuYnoE7jzPTh44pyLnH32ADXTi85gtxoIwzU4oIh8=';
const display = '1f22284ecd3082c62d98f3e2740d807d1fe722a7381e4ecf3cee047a62eed17a';

describe('T04 public Go Bitcoin hash representations', () => {
  it('decodes a real plan []byte Base64 hash to the independently recorded Core input txid', () => {
    expect(bitcoinHash(encoded)).toBe(display);
  });
  it('decodes a Go [32]byte numeric array using Bitcoin byte order', () => {
    expect(bitcoinHash([...Buffer.from(encoded, 'base64')])).toBe(display);
  });
  it('preserves a Bitcoin display hex hash without reversing it again', () => {
    expect(bitcoinHash(display.toUpperCase())).toBe(display);
  });
  it('rejects malformed or ambiguous hashes', () => {
    for (const invalid of ['', 'deadbeef', null, [256, ...Array(31).fill(0)], Array(31).fill(0)]) {
      expect(() => bitcoinHash(invalid)).toThrow('HASH');
    }
  });
});
