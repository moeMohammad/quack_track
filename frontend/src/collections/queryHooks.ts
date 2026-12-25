import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMe } from '../auth/queryHooks';
import type { MediaType, MediaVariant } from '../types';
import type {
  AddCollectionItemInput,
  CollectionInput,
  CollectionSummary,
} from './api';
import {
  addCollectionItem,
  createCollection,
  deleteCollection,
  getUserCollection,
  listMyCollections,
  listUserCollections,
  removeCollectionItem,
  reorderCollectionItems,
  updateCollection,
} from './api';

export function userCollectionsKey(username: string) {
  return ['collections', 'user', username.toLowerCase()] as const;
}

export function collectionDetailKey(username: string, slug: string) {
  return ['collections', 'detail', username.toLowerCase(), slug] as const;
}

export function myCollectionsKey(mediaType?: MediaType | null, tmdbId?: number | null, mediaVariant: MediaVariant = 'main') {
  return ['collections', 'mine', mediaType ?? null, tmdbId ?? null, mediaVariant] as const;
}

function invalidateCollections(
  qc: ReturnType<typeof useQueryClient>,
  username?: string | null,
  media?: AddCollectionItemInput | null,
) {
  const collectionsRefetched = qc.invalidateQueries({ queryKey: ['collections'] });
  if (username) {
    qc.invalidateQueries({ queryKey: ['user-profile', username.toLowerCase()] });
  }
  if (media) {
    qc.invalidateQueries({ queryKey: ['library', media.mediaType, media.tmdbId, media.mediaVariant ?? 'main'] });
    qc.invalidateQueries({ queryKey: ['catalog', 'detail', media.mediaType, media.tmdbId] });
    if (username) {
      qc.invalidateQueries({ queryKey: ['user-library', username.toLowerCase()] });
    } else {
      qc.invalidateQueries({ queryKey: ['user-library'] });
    }
  }
  return collectionsRefetched;
}

export function useUserCollections(username: string | null | undefined) {
  return useQuery({
    queryKey: username ? userCollectionsKey(username) : ['collections', 'user', 'none'],
    queryFn: ({ signal }) => listUserCollections(username as string, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useCollectionDetail(username: string | null | undefined, slug: string | null | undefined) {
  return useQuery({
    queryKey: username && slug ? collectionDetailKey(username, slug) : ['collections', 'detail', 'none'],
    queryFn: ({ signal }) => getUserCollection(username as string, slug as string, { signal }),
    enabled: Boolean(username && slug),
    staleTime: 30_000,
  });
}

export function useMyCollectionsForMedia(
  mediaType: MediaType | null | undefined,
  tmdbId: number | null | undefined,
  enabled = true,
  mediaVariant: MediaVariant = 'main',
) {
  const me = useMe();
  return useQuery({
    queryKey: myCollectionsKey(mediaType, tmdbId, mediaVariant),
    queryFn: ({ signal }) => listMyCollections(mediaType as MediaType, tmdbId as number, mediaVariant, { signal }),
    enabled: enabled && Boolean(me.data) && Boolean(mediaType) && typeof tmdbId === 'number',
    staleTime: 15_000,
  });
}

export function useCreateCollection() {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: (input: CollectionInput) => createCollection(input),
    onSuccess: () => void invalidateCollections(qc, me.data?.username ?? null),
  });
}

export function useUpdateCollection(collectionId: string) {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: (input: CollectionInput) => updateCollection(collectionId, input),
    onSuccess: () => void invalidateCollections(qc, me.data?.username ?? null),
  });
}

export function useDeleteCollection(collectionId: string) {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: () => deleteCollection(collectionId),
    onSuccess: () => void invalidateCollections(qc, me.data?.username ?? null),
  });
}

export function useAddCollectionItem() {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: ({ collectionId, item }: { collectionId: string; item: AddCollectionItemInput }) =>
      addCollectionItem(collectionId, item),
    // Pending until the refetch, so the button never flips back to "Add" before the list has the item.
    onSuccess: (_data, variables) => invalidateCollections(qc, me.data?.username ?? null, variables.item),
  });
}

export function useRemoveCollectionItem(collectionId: string) {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: (itemId: string) => removeCollectionItem(collectionId, itemId),
    onSuccess: () => void invalidateCollections(qc, me.data?.username ?? null),
  });
}

export function useRemoveCurrentMediaFromCollection(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: async (collection: CollectionSummary) => {
      if (!me.data?.username) {
        throw new Error('Sign in to edit collections');
      }
      const detail = await getUserCollection(me.data.username, collection.slug);
      const item = detail.items.find(
        (entry) =>
          entry.mediaType === mediaType &&
          entry.tmdbId === tmdbId &&
          (entry.mediaVariant ?? 'main') === mediaVariant,
      );
      if (!item) {
        return;
      }
      await removeCollectionItem(collection.id, item.id);
    },
    onSuccess: () => void invalidateCollections(qc, me.data?.username ?? null, { mediaType, tmdbId, mediaVariant }),
  });
}

export function useReorderCollectionItems(collectionId: string) {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: (itemIds: string[]) => reorderCollectionItems(collectionId, itemIds),
    onSuccess: (detail) => {
      invalidateCollections(qc, me.data?.username ?? detail.owner.username);
      qc.setQueryData(collectionDetailKey(detail.owner.username, detail.slug), detail);
    },
  });
}
