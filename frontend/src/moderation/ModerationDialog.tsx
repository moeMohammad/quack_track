import { useState } from 'react';
import { ConfirmDialog } from './ConfirmDialog';
import { ReasonDialog } from './ReasonDialog';
import { useCreateReport } from './queryHooks';

export type ModerationAction = 'report' | 'delete';

interface Props {
  action: ModerationAction;
  targetType: 'post' | 'review';
  targetId: string;
  isOwn: boolean;
  deletion: { isPending: boolean; error: Error | null };
  onDelete: (input: { reason: string | null; warnUser: boolean }) => void;
  onClose: () => void;
}

export function ModerationDialog({ action, targetType, targetId, isOwn, deletion, onDelete, onClose }: Props) {
  const [warnUser, setWarnUser] = useState(false);
  const createReport = useCreateReport();

  if (action === 'report') {
    return (
      <ReasonDialog
        title={`Report ${targetType}`}
        submitLabel="Submit report"
        pending={createReport.isPending}
        error={createReport.error?.message}
        onCancel={onClose}
        onSubmit={(reason) => createReport.mutate({ targetType, targetId, reason }, { onSuccess: onClose })}
      />
    );
  }

  if (isOwn) {
    return (
      <ConfirmDialog
        title={`Delete ${targetType}`}
        message={`Are you sure you want to delete this ${targetType}?`}
        confirmLabel={`Delete ${targetType}`}
        pending={deletion.isPending}
        error={deletion.error?.message}
        onCancel={onClose}
        onConfirm={() => onDelete({ reason: null, warnUser: false })}
      />
    );
  }

  return (
    <ReasonDialog
      title={`Delete ${targetType}`}
      submitLabel={`Delete ${targetType}`}
      pending={deletion.isPending}
      error={deletion.error?.message}
      warnOption
      warnValue={warnUser}
      onWarnChange={setWarnUser}
      onCancel={onClose}
      onSubmit={(reason) => onDelete({ reason, warnUser })}
    />
  );
}
