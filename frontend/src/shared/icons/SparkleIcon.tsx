type Props = {
  size?: number;
  strokeWidth?: number | string;
};

export function SparkleIcon({ size = 20, strokeWidth = 1.75 }: Props) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      <path d="M9.5 4.5C9.5 10 12.2 13.5 17.5 13.5C12.2 13.5 9.5 17 9.5 22.5C9.5 17 6.8 13.5 1.5 13.5C6.8 13.5 9.5 10 9.5 4.5Z" />
      <path d="M19 2.5v6" />
      <path d="M16 5.5h6" />
    </svg>
  );
}
