import { apiFetch } from '../api/client';
import type { AuthUser } from '../auth/types';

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

function apiPost<T>(path: string, body: unknown): Promise<T> {
  return apiFetch<T>(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });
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
