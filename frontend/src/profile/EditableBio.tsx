import { useRef, useState } from 'react';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { useUpdateMe } from '../auth/queryHooks';

const BIO_MAX_LENGTH = 280;

function isInsideLink(target: EventTarget) {
  return target instanceof Element && target.closest('a') !== null;
}

export function EditableBio({ bio }: { bio: string | null }) {
  const [isEditing, setIsEditing] = useState(false);
  const [draft, setDraft] = useState(bio ?? '');
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const updateMe = useUpdateMe();

  const startEdit = () => {
    setDraft(bio ?? '');
    updateMe.reset();
    setIsEditing(true);
  };

  const cancel = () => setIsEditing(false);

  const save = () => {
    updateMe.mutate(
      { bio: draft.trim() },
      { onSuccess: () => setIsEditing(false) }
    );
  };

  const overLimit = draft.length > BIO_MAX_LENGTH;
  const unchanged = draft.trim() === (bio ?? '').trim();

  if (!isEditing) {
    return (
      <div
        onClick={(e) => {
          if (!isInsideLink(e.target)) startEdit();
        }}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (isInsideLink(e.target)) return;
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            startEdit();
          }
        }}
        style={{
          margin: '4px 0 10px',
          padding: '4px 8px 4px 0',
          color: bio ? 'var(--text-dim)' : 'var(--text-mute)',
          fontSize: 14,
          maxWidth: 520,
          cursor: 'pointer',
          fontStyle: bio ? 'normal' : 'italic',
        }}
        title="Click to edit bio"
      >
        {bio ? <MarkdownContent content={bio} /> : 'Add a bio'}
      </div>
    );
  }

  return (
    <div style={{ margin: '4px 0 10px', maxWidth: 520, display: 'grid', gap: 8 }}>
      <MarkdownToolbar
        textareaRef={textareaRef}
        value={draft}
        onChange={setDraft}
        maxLength={BIO_MAX_LENGTH}
      />
      <textarea
        ref={textareaRef}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        autoFocus
        rows={3}
        placeholder="Tell people a little about yourself..."
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            cancel();
          } else if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && !overLimit && !unchanged) {
            e.preventDefault();
            save();
          }
        }}
        style={{
          padding: '8px 10px',
          background: 'var(--bg-card)',
          border: `1px solid ${overLimit ? 'var(--danger)' : 'var(--border)'}`,
          borderRadius: 8,
          color: 'var(--text)',
          fontSize: 14,
          fontFamily: 'inherit',
          outline: 'none',
          resize: 'vertical',
          minHeight: 72,
          lineHeight: 1.5,
        }}
      />
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
        <span style={{ fontSize: 12, color: overLimit ? 'var(--danger)' : 'var(--text-mute)' }}>
          {draft.length} / {BIO_MAX_LENGTH}
        </span>
        <div style={{ display: 'flex', gap: 8 }}>
          <button
            type="button"
            className="btn btn-ghost"
            onClick={cancel}
            disabled={updateMe.isPending}
          >
            Cancel
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={save}
            disabled={overLimit || unchanged || updateMe.isPending}
          >
            {updateMe.isPending ? 'Saving…' : 'Save'}
          </button>
        </div>
      </div>
      {updateMe.isError && (
        <div style={{ fontSize: 12, color: 'var(--danger)' }}>
          {updateMe.error instanceof Error ? updateMe.error.message : 'Failed to save'}
        </div>
      )}
    </div>
  );
}
