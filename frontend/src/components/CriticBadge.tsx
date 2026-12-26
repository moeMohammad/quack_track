import { DuckFace } from './UserRoleTag';

interface Props {
  isCritic?: boolean;
}

export function CriticBadge({ isCritic }: Props) {
  if (!isCritic) {
    return null;
  }

  return (
    <span className="user-role-tag critic-badge" aria-label="Critic badge">
      <span className="user-role-tag-icon" aria-hidden="true">
        <svg className="user-role-tag-svg" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <DuckFace />
          <g className="critic-badge-beret" transform="rotate(-10 23 14)">
            <path d="M12 19.8C6.6 19.6 4.4 16.8 5.6 13.8 7.8 8.6 14.8 6.2 22.6 6.4c8.4.2 14.8 3.8 14.6 8.8-.1 3.4-3.6 4.6-7.6 4.6Z" />
            <path className="critic-badge-beret-stem" d="M23.4 6.8c-.3-1.8.2-3.2 1.6-4.2" />
          </g>
          <g className="critic-badge-monocle">
            <circle cx="18.9" cy="25.6" r="5.4" />
            <path d="M14.6 29c-2.6 3.4-3 7.6-1.2 11.6" />
          </g>
        </svg>
      </span>
      <span className="user-role-tag-label">Critic</span>
    </span>
  );
}
