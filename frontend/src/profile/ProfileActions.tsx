import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMe } from '../auth/queryHooks';
import { ReasonDialog } from '../moderation/ReasonDialog';
import { useCreateReport } from '../moderation/queryHooks';
import { useFollowUser, useUnfollowUser } from '../users/queryHooks';

export function ProfileActions({ userId, username, isFollowing }: { userId: string; username: string; isFollowing: boolean }) {
  const navigate = useNavigate();
  const me = useMe();
  const follow = useFollowUser(username);
  const unfollow = useUnfollowUser(username);
  const createReport = useCreateReport();
  const [reportDialogOpen, setReportDialogOpen] = useState(false);
  const pending = follow.isPending || unfollow.isPending;

  const openReportDialog = () => {
    if (!me.data) {
      navigate('/login');
      return;
    }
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
          onClick={() => (isFollowing ? unfollow.mutate() : follow.mutate())}
          disabled={pending}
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
