import type { AuthUser } from '../auth/types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export type ProfileMediaSlot = 'avatar' | 'banner';

export interface CreateProfileMediaUploadInput {
  slot: ProfileMediaSlot;
  contentType: string;
  fileSize: number;
}

export interface CompleteProfileMediaUploadInput {
  slot: ProfileMediaSlot;
  objectKey: string;
}

export interface ProfileMediaUploadTarget {
  objectKey: string;
  publicUrl: string;
  uploadUrl: string;
  uploadHeaders: Record<string, string>;
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiPost<T>(path: string, body: unknown): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  return (await response.json()) as T;
}

export function createProfileMediaUpload(input: CreateProfileMediaUploadInput) {
  return apiPost<ProfileMediaUploadTarget>('/api/profile-media/upload', input);
}

export function completeProfileMediaUpload(input: CompleteProfileMediaUploadInput) {
  return apiPost<AuthUser>('/api/profile-media/complete', input);
}

export async function uploadProfileMediaBlob(
  uploadUrl: string,
  blob: Blob,
  headers: Record<string, string>,
) {
  const response = await fetch(uploadUrl, {
    method: 'PUT',
    headers,
    body: blob,
  });

  if (!response.ok) {
    throw new Error(response.statusText || 'Upload failed');
  }
}
