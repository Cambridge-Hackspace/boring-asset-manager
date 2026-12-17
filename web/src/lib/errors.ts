import { ApiError } from './api';

/** A message for showing a failed request to the user. */
export function messageOf(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof TypeError) return '无法连接到 BAM!。请检查网络连接后重试。';
  return err instanceof Error ? err.message : String(err);
}
