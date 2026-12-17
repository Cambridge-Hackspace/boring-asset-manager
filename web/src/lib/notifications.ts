// Helpers for notification channels and their delivery log (docs/notifications.md).

import type { Delivery } from './models';

/** What became of a delivery, in words. */
export function outcome(d: Pick<Delivery, 'status' | 'attempts'>): string {
  const tries = (n: number) => `已尝试 ${n} 次`;
  switch (d.status) {
    case 'sent':
      return d.attempts > 1 ? `${tries(d.attempts)}后发送成功` : '已发送';
    case 'failed':
      return d.attempts > 1 ? `${tries(d.attempts)}后失败` : '发送失败';
    default:
      return d.attempts === 0 ? '等待发送' : `等待重试（${tries(d.attempts)}）`;
  }
}
