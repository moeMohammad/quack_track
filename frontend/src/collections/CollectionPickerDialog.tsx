import { useState } from 'react';
import type { MediaType, MediaVariant } from '../types';
import type { CollectionSummary } from './api';
import {
  useAddCollectionItem,
  useCreateCollection,
  useMyCollectionsForMedia,
  useRemoveCurrentMediaFromCollection,
} from './queryHooks';

interface Props {
  open: boolean;
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  title: string;
  onClose: () => void;
}

export function CollectionPickerDialog({ open, mediaType, mediaVariant = 'main', tmdbId, title, onClose }: Props) {
  const query = useMyCollectionsForMedia(mediaType, tmdbId, open, mediaVariant);
  const collections = query.data ?? [];
  const add = useAddCollectionItem();
  const removeCurrent = useRemoveCurrentMediaFromCollection(mediaType, tmdbId, mediaVariant);
  const [creating, setCreating] = useState(false);

  if (!open) {
    return null;
  }

  return (
    <div
      role="presentation"
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 300,
        background: 'rgba(0,0,0,0.62)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: 18,
      }}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={`Collections for ${title}`}
        className="card"
        style={{
          width: 'min(560px, 100%)',
          maxHeight: 'min(720px, calc(100vh - 36px))',
          overflow: 'auto',
          padding: 20,
          boxShadow: '0 24px 80px rgba(0,0,0,0.42)',
        }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 16 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 20, fontWeight: 700, letterSpacing: '-0.01em' }}>Collections</h2>
            <div style={{ color: 'var(--text-mute)', fontSize: 12, marginTop: 4 }}>{title}</div>
          </div>
          <button className="btn btn-ghost" type="button" onClick={onClose} aria-label="Close collections">
            <CloseIcon />
          </button>
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 18 }}>
          <button className="btn" type="button" onClick={() => setCreating((value) => !value)}>
            <FolderPlusIcon />
            New collection
          </button>
        </div>

        {creating && (
          <CreateAndAddForm
            mediaType={mediaType}
            mediaVariant={mediaVariant}
            tmdbId={tmdbId}
            onDone={() => setCreating(false)}
          />
        )}

        {query.isLoading && (
          <div style={{ padding: '18px 0', color: 'var(--text-dim)', fontSize: 14 }}>
            Loading collections...
          </div>
        )}

        {!query.isLoading && collections.length === 0 && (
          <div style={{ padding: '22px 0', color: 'var(--text-dim)', fontSize: 14 }}>
            No collections yet.
          </div>
        )}

        {collections.length > 0 && (
          <div style={{ display: 'grid', gap: 10, marginTop: 14 }}>
            {collections.map((collection) => (
              <CollectionPickerRow
                key={collection.id}
                collection={collection}
                pending={add.isPending || removeCurrent.isPending}
                onAdd={() => add.mutate({ collectionId: collection.id, item: { mediaType, tmdbId, mediaVariant } })}
                onRemove={() => removeCurrent.mutate(collection)}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function CreateAndAddForm({
  mediaType,
  mediaVariant,
  tmdbId,
  onDone,
}: {
  mediaType: MediaType;
  mediaVariant: MediaVariant;
  tmdbId: number;
  onDone: () => void;
}) {
  const create = useCreateCollection();
  const add = useAddCollectionItem();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    try {
      const collection = await create.mutateAsync({
        name,
        description: description.trim() ? description : null,
      });
      await add.mutateAsync({
        collectionId: collection.id,
        item: { mediaType, tmdbId, mediaVariant },
      });
      setName('');
      setDescription('');
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create collection');
    }
  };

  return (
    <form
      onSubmit={submit}
      style={{
        display: 'grid',
        gap: 10,
        marginTop: 14,
        padding: 14,
        borderRadius: 8,
        background: 'var(--bg-card)',
        border: '1px solid var(--border-soft)',
      }}
    >
      <label style={{ display: 'grid', gap: 6, color: 'var(--text-dim)', fontSize: 12 }}>
        Collection name
        <input
          aria-label="Collection name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          maxLength={80}
          style={inputStyle}
        />
      </label>
      <label style={{ display: 'grid', gap: 6, color: 'var(--text-dim)', fontSize: 12 }}>
        Description (Optional)
        <input
          aria-label="Description (Optional)"
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          maxLength={500}
          style={inputStyle}
        />
      </label>
      <div className="dialog-actions">
        <button className="btn btn-ghost" type="button" onClick={onDone}>
          Cancel
        </button>
        <button className="btn btn-primary" type="submit" disabled={!name.trim() || create.isPending || add.isPending}>
          Create and add
        </button>
      </div>
      {error && <div style={{ color: 'salmon', fontSize: 12 }}>{error}</div>}
    </form>
  );
}

function CollectionPickerRow({
  collection,
  pending,
  onAdd,
  onRemove,
}: {
  collection: CollectionSummary;
  pending: boolean;
  onAdd: () => void;
  onRemove: () => void;
}) {
  const included = collection.containsRequestedMedia === true;
  return (
    <div
      className="collection-picker-row"
      style={{
        padding: 12,
        borderRadius: 8,
        background: 'var(--bg-card)',
        border: '1px solid var(--border-soft)',
      }}
    >
      <div style={{ minWidth: 0 }}>
        <div
          style={{
            fontSize: 14,
            fontWeight: 650,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {collection.name}
        </div>
        <div style={{ color: 'var(--text-mute)', fontSize: 12, marginTop: 3 }}>
          {collection.itemCount.toLocaleString()} {collection.itemCount === 1 ? 'title' : 'titles'}
        </div>
      </div>
      <button
        className={included ? 'btn' : 'btn btn-primary'}
        type="button"
        onClick={included ? onRemove : onAdd}
        disabled={pending}
      >
        {included ? `Remove from ${collection.name}` : `Add to ${collection.name}`}
      </button>
    </div>
  );
}

function FolderPlusIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
      <path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
      <path d="M12 10v6M9 13h6" />
    </svg>
  );
}

function CloseIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4">
      <path d="M6 6l12 12M18 6 6 18" />
    </svg>
  );
}

const inputStyle: React.CSSProperties = {
  width: '100%',
  minWidth: 0,
  boxSizing: 'border-box',
  background: 'var(--bg)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  color: 'var(--text)',
  font: 'inherit',
  padding: '9px 11px',
};
