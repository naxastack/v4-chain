import { initializeAllCaches } from '../caches/block-cache';

// Rollback and ownership changes reload from the primary, never a lagging replica.
export async function refreshDataCaches(): Promise<void> {
  await initializeAllCaches();
}
