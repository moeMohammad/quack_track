import { apiFetch } from '../api/client';

export type ReportTargetType = 'post' | 'review' | 'comment' | 'user';

export interface ReportInput {
  targetType: ReportTargetType;
  targetId: string;
  reason: string;
}

export async function createReport(input: ReportInput): Promise<void> {
  return apiFetch<void>('/api/reports', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}
