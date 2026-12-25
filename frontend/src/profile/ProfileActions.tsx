import { useState } from 'react';
import { ReasonDialog } from '../moderation/ReasonDialog';
import { useCreateReport } from '../moderation/queryHooks';
import { useSetFollowing } from '../users/queryHooks';

export function ProfileActions({ userId, username, isFollowing }: { userId: string; username: string; isFollowing: boolean }) {
  const setFollowing = useSetFollowing(username);
  const createReport = useCreateReport();
  const [reportDialogOpen, setReportDialogOpen] = useState(false);

  const openReportDialog = () => {
    createReport.reset();
    setReportDialogOpen(true);
  };

  const submitReport = (reason: string) => {
    createReport.mutate(
      { targetType: 'user', targetId: userId, reason },
      { onSuccess: () => setReportDialogOpen(false) },
    );
  };

  return (
    <>
      <div style={{ display: 'flex', gap: 8, paddingBottom: 8, flexWrap: 'wrap' }}>
        <button
          className={isFollowing ? 'btn' : 'btn btn-primary'}
          onClick={() => setFollowing.mutate(!isFollowing)}
          disabled={setFollowing.isPending}
        >
          {isFollowing ? 'Following' : 'Follow'}
        </button>
        <button
          type="button"
          className="btn"
          onClick={openReportDialog}
          disabled={createReport.isPending}
        >
          Report
        </button>
      </div>
      {reportDialogOpen && (
        <ReasonDialog
          title="Report user"
          submitLabel="Submit report"
          pending={createReport.isPending}
          error={createReport.error?.message ?? null}
          onCancel={() => setReportDialogOpen(false)}
          onSubmit={submitReport}
        />
      )}
    </>
  );
}
