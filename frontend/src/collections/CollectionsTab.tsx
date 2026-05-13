import { useState } from 'react';
import type { NavFn } from '../types';
import { Skeleton } from '../components/Skeleton';
import { CollectionFolderCard } from './CollectionFolderCard';
import { useCreateCollection, useUserCollections } from './queryHooks';

interface Props {
  username: string | null;
  isSelf: boolean;
  onNav: NavFn;
}

export function CollectionsTab({ username, isSelf, onNav }: Props) {
  const query = useUserCollections(username);
  const collections = query.data ?? [];
  const [creating, setCreating] = useState(false);

  if (!username) {
    return <EmptyCollections label="No profile selected." onBrowse={() => onNav('browse')} />;
  }

  return (
    <div style={{ paddingBottom: 80 }}>
      <div className="section-head">
        <h2>Collections</h2>
        {isSelf && (
          <button className="btn btn-primary" type="button" onClick={() => setCreating((value) => !value)}>
            <FolderPlusIcon />
            New collection
          </button>
        )}
      </div>

      {creating && (
        <CreateCollectionForm
          onCancel={() => setCreating(false)}
          onCreated={() => setCreating(false)}
        />
      )}

      {query.isLoading && <CollectionsLoadingSkeleton />}

      {!query.isLoading && collections.length === 0 && (
        <EmptyCollections
          label={isSelf ? 'No collections yet' : 'No public collections yet'}
          onBrowse={() => onNav('browse')}
        />
      )}

      {collections.length > 0 && (
        <div className="collection-folder-grid">
          {collections.map((collection) => (
            <CollectionFolderCard key={collection.id} collection={collection} username={username} />
          ))}
        </div>
      )}
    </div>
  );
}

function CollectionsLoadingSkeleton() {
  return (
    <div className="collection-folder-grid" aria-label="Loading collections" aria-busy="true">
      {Array.from({ length: 3 }, (_, index) => (
        <div key={index} className="card" style={{ padding: 18 }}>
          <Skeleton style={{ width: '100%', height: 80, marginBottom: 14 }} />
          <Skeleton style={{ width: '70%', height: 16, marginBottom: 10 }} />
          <Skeleton style={{ width: '46%', height: 12 }} />
        </div>
      ))}
    </div>
  );
}

function CreateCollectionForm({
  onCancel,
  onCreated,
}: {
  onCancel: () => void;
  onCreated: () => void;
}) {
  const create = useCreateCollection();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    try {
      await create.mutateAsync({
        name,
        description: description.trim() ? description : null,
      });
      setName('');
      setDescription('');
      onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create collection');
    }
  };

  return (
    <form
      className="card form-grid"
      onSubmit={submit}
      style={{
        padding: 18,
        marginBottom: 22,
      }}
    >
      <label style={{ display: 'grid', gap: 6, fontSize: 12, color: 'var(--text-dim)' }}>
        Collection name
        <input
          aria-label="Collection name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          maxLength={80}
          style={inputStyle}
        />
      </label>
      <label style={{ display: 'grid', gap: 6, fontSize: 12, color: 'var(--text-dim)' }}>
        Description (Optional)
        <input
          aria-label="Description (Optional)"
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          maxLength={500}
          style={inputStyle}
        />
      </label>
      <div className="form-actions">
        <button className="btn btn-ghost" type="button" onClick={onCancel}>
          Cancel
        </button>
        <button className="btn btn-primary" type="submit" disabled={create.isPending || !name.trim()}>
          Create collection
        </button>
      </div>
      {error && (
        <div style={{ gridColumn: '1 / -1', color: 'salmon', fontSize: 12 }}>
          {error}
        </div>
      )}
    </form>
  );
}

function EmptyCollections({ label, onBrowse }: { label: string; onBrowse: () => void }) {
  return (
    <div className="card" style={{ padding: 36, maxWidth: 540, margin: '0 auto', textAlign: 'center' }}>
      <div style={{ fontSize: 18, fontWeight: 600, marginBottom: 8, letterSpacing: '-0.01em' }}>
        {label}
      </div>
      <p style={{ margin: '0 0 20px', color: 'var(--text-dim)', fontSize: 13.5, lineHeight: 1.6 }}>
        Group shows and movies into a themed shelf.
      </p>
      <button className="btn btn-primary" type="button" onClick={onBrowse}>
        Browse catalog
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

const inputStyle: React.CSSProperties = {
  width: '100%',
  minWidth: 0,
  boxSizing: 'border-box',
  background: 'var(--bg-card)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  color: 'var(--text)',
  font: 'inherit',
  padding: '9px 11px',
};
