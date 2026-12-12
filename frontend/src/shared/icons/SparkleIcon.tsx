type Props = {
  size?: number;
};

export function SparkleIcon({ size = 15 }: Props) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden
    >
      <path d="M10 4Q10 13 18 13Q10 13 10 22Q10 13 2 13Q10 13 10 4Z" />
      <path d="M19 2.5Q19 6 22.5 6Q19 6 19 9.5Q19 6 15.5 6Q19 6 19 2.5Z" />
    </svg>
  );
}
