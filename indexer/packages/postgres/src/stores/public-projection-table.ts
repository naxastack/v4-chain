import Transaction from '../helpers/transaction';
import { publicProjectionModel, PublicProjectionTable } from '../models/public-projection-model';

export async function findPublicProjection(
  table: PublicProjectionTable, key: Record<string, string | number>, txId?: number,
) {
  return publicProjectionModel(table).query(Transaction.get(txId)).where(key).first();
}
