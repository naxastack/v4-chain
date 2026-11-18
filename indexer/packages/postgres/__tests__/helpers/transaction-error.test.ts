import Transaction from '../../src/helpers/transaction';

it('releases the tracked transaction even if rollback rejects', async () => {
  const id = 987654; const failure = new Error('connection lost during rollback');
  Transaction.transactions[id] = { rollback: () => Promise.reject(failure) } as any;
  await expect(Transaction.rollback(id)).rejects.toThrow(failure);
  expect(Transaction.transactions[id]).toBeUndefined();
});
