import type { MediaType, MediaVariant } from '../types';
import type { ContentVisibility } from '../seo/robots';
import type { UserSummary } from '../users/api';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export interface CollectionMedia {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
  tmdbId: number;
  title: string;
  releaseYear: number | null;
  posterPath: string | null;
  backdropPath: string | null;
}

export interface CollectionItem extends CollectionMedia {
  id: string;
  position: number;
  addedAt: string;
}

export interface CollectionSummary {
  id: string;
  name: string;
  slug: string;
  description: string | null;
  itemCount: number;
  previewItems: CollectionMedia[];
  createdAt: string;
  updatedAt: string;
  ownedByViewer: boolean;
  containsRequestedMedia: boolean | null;
  visibility: ContentVisibility;
}

export interface CollectionDetail {
  id: string;
  owner: UserSummary;
  name: string;
  slug: string;
  description: string | null;
  itemCount: number;
  items: CollectionItem[];
  createdAt: string;
  updatedAt: string;
  ownedByViewer: boolean;
  visibility: ContentVisibility;
}

export interface CreateCollectionInput {
  name: string;
  description?: string | null;
}

export interface UpdateCollectionInput {
  name: string;
  description?: string | null;
}

export interface AddCollectionItemInput {
  mediaType: MediaType;
  tmdbId: number;
  mediaVariant?: MediaVariant;
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...init?.headers,
    },
    ...init,
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

function buildQuery(params: Record<string, string | number | null | undefined>) {
  const searchParams = new URLSearchParams();

  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') {
      searchParams.set(key, String(value));
    }
  });

  const query = searchParams.toString();
  return query ? `?${query}` : '';
}

export function listUserCollections(username: string) {
  return apiFetch<CollectionSummary[]>(`/api/users/${encodeURIComponent(username)}/collections`);
}

export function getUserCollection(username: string, slug: string) {
  return apiFetch<CollectionDetail>(
    `/api/users/${encodeURIComponent(username)}/collections/${encodeURIComponent(slug)}`,
  );
}

export function listMyCollections(mediaType?: MediaType | null, tmdbId?: number | null, mediaVariant: MediaVariant = 'main') {
  return apiFetch<CollectionSummary[]>(
    `/api/collections${buildQuery({ mediaType, tmdbId, mediaVariant: mediaVariant === 'specials' ? mediaVariant : undefined })}`,
  );
}

export function createCollection(input: CreateCollectionInput) {
  return apiFetch<CollectionSummary>('/api/collections', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function updateCollection(collectionId: string, input: UpdateCollectionInput) {
  return apiFetch<CollectionSummary>(`/api/collections/${collectionId}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export function deleteCollection(collectionId: string) {
  return apiFetch<void>(`/api/collections/${collectionId}`, {
    method: 'DELETE',
  });
}

export function addCollectionItem(collectionId: string, input: AddCollectionItemInput) {
  return apiFetch<CollectionItem>(`/api/collections/${collectionId}/items`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function removeCollectionItem(collectionId: string, itemId: string) {
  return apiFetch<void>(`/api/collections/${collectionId}/items/${itemId}`, {
    method: 'DELETE',
  });
}

export function reorderCollectionItems(collectionId: string, itemIds: string[]) {
  return apiFetch<CollectionDetail>(`/api/collections/${collectionId}/items/order`, {
    method: 'PUT',
    body: JSON.stringify({ itemIds }),
  });
}
