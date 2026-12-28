interface Props {
  isCritic?: boolean;
}

export function CriticBadge({ isCritic }: Props) {
  if (!isCritic) {
    return null;
  }

  return (
    <span className="critic-badge" aria-label="Critic badge">
      <svg className="critic-badge-nib" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <path
          fillRule="evenodd"
          transform="rotate(42 8 8)"
          d="M8 16 3.4 8.6C3.2 5.8 4.6 3 5.2.4h5.6c.6 2.6 2 5.4 1.8 8.2ZM7.6 8.9v4.3h.8V8.9a1.5 1.5 0 1 0-.8 0Z"
        />
      </svg>
      Critic
    </span>
  );
}
