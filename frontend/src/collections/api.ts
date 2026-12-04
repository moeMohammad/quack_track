import { apiFetch } from '../api/client';
import type { MediaType, MediaVariant } from '../types';
import type { ContentVisibility } from '../seo/robots';
import type { UserSummary } from '../users/api';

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

export function listUserCollections(username: string, init?: RequestInit) {
  return apiFetch<CollectionSummary[]>(`/api/users/${encodeURIComponent(username)}/collections`, init);
}

export function getUserCollection(username: string, slug: string, init?: RequestInit) {
  return apiFetch<CollectionDetail>(
    `/api/users/${encodeURIComponent(username)}/collections/${encodeURIComponent(slug)}`,
    init,
  );
}

export function listMyCollections(
  mediaType?: MediaType | null,
  tmdbId?: number | null,
  mediaVariant: MediaVariant = 'main',
  init?: RequestInit,
) {
  return apiFetch<CollectionSummary[]>(
    `/api/collections${buildQuery({ mediaType, tmdbId, mediaVariant: mediaVariant === 'specials' ? mediaVariant : undefined })}`,
    init,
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
