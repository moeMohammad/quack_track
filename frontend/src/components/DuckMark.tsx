interface Props {
  size?: number;
  color?: string;
}

export function DuckMark({ size = 22, color = 'currentColor' }: Props) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      style={{ flexShrink: 0 }}
    >
      <ellipse cx="17" cy="22" rx="11" ry="6" fill={color} />
      <circle cx="11" cy="11" r="6.5" fill={color} />
      <path
        d="M16 10.5h6.5c0.9 0 1.3 1 0.7 1.7l-1.3 1.5c-0.5 0.6-1.2 0.9-1.9 0.9H16V10.5z"
        fill="#f5a623"
      />
      <circle cx="12" cy="9.5" r="1.3" fill="#ffffff" />
      <circle cx="12.2" cy="9.6" r="0.7" fill="#0f1419" />
    </svg>
  );
}
