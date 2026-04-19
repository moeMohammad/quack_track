import type { ActivityItem, NavFn } from '../types';
import { DEMO_SOCIAL_POSTS } from '../data';
import { Avatar } from '../components/Avatar';
import { useMe } from '../auth/queryHooks';

interface Props {
  onNav: NavFn;
}

export function SocialPage({ onNav }: Props) {
  const me = useMe();
  const loggedIn = Boolean(me.data);

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80, maxWidth: 720 }}>
      <div style={{ marginBottom: 18 }}>
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 600, letterSpacing: '-0.02em' }}>Social</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 13 }}>
          A preview of what the community is posting on QuackTrack.
        </p>
      </div>

      {!loggedIn && (
        <div
          className="card"
          style={{
            padding: 16,
            marginBottom: 18,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 12,
            flexWrap: 'wrap',
            background: 'var(--bg-card)',
          }}
        >
          <div style={{ fontSize: 13, color: 'var(--text-dim)', lineHeight: 1.5 }}>
            Sign up to post updates, follow friends, and build your own list.
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <button className="btn" onClick={() => onNav('login')}>
              Log in
            </button>
            <button className="btn btn-primary" onClick={() => onNav('signup')}>
              Sign up
            </button>
          </div>
        </div>
      )}

      <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
        {DEMO_SOCIAL_POSTS.map((a) => (
          <ActivityCard key={a.id} activity={a} />
        ))}
      </div>
    </div>
  );
}

function ActivityCard({ activity }: { activity: ActivityItem }) {
  return (
    <div className="card" style={{ padding: 14 }}>
      <div style={{ display: 'flex', gap: 12, alignItems: 'flex-start' }}>
        <Avatar name={activity.avatar} hue={activity.avatarHue} size={36} />
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontSize: 13, lineHeight: 1.5 }}>
            <span style={{ fontWeight: 600 }}>{activity.user}</span>{' '}
            <span style={{ color: 'var(--text-dim)' }}>{activity.action}</span>{' '}
            <span style={{ fontWeight: 600 }}>{activity.target}</span>
            {activity.detail && (
              <span style={{ color: 'var(--accent)', fontFamily: 'var(--font-mono)', marginLeft: 6 }}>
                {activity.detail}
              </span>
            )}
          </div>
          {activity.review && (
            <p
              style={{
                margin: '8px 0 0',
                fontSize: 13.5,
                lineHeight: 1.55,
                color: 'var(--text)',
                textWrap: 'pretty',
              }}
            >
              {activity.review}
            </p>
          )}
          <div
            style={{
              display: 'flex',
              gap: 16,
              marginTop: 10,
              fontSize: 12,
              color: 'var(--text-mute)',
            }}
          >
            <span>{activity.time}</span>
            <span>·</span>
            <span>{activity.likes} likes</span>
            <span>·</span>
            <span>{activity.replies} replies</span>
          </div>
        </div>
      </div>
    </div>
  );
}
