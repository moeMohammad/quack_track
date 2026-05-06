const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export type ReportTargetType = 'post' | 'review' | 'comment' | 'user';

export interface ReportInput {
  targetType: ReportTargetType;
  targetId: string;
  reason: string;
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

export async function createReport(input: ReportInput): Promise<void> {
  const response = await fetch(`${API_BASE_URL}/api/reports`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }
}
