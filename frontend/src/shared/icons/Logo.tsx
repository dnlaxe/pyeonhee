import { Link } from "react-router";

export function LogoMark({ extraClass }: { extraClass?: string }) {
  return (
    <span
      className={`logo-mark relative inline-flex shrink-0 items-center justify-center${
        extraClass ? ` ${extraClass}` : ""
      }`}
      aria-hidden
    >
      <svg
        viewBox="0 0 22 30"
        width="22"
        height="30"
        fill="none"
        className="block h-full w-auto"
      >
        <path
          d="M1 16.5V26A3 3 0 0 0 7 26V20.165A10 10 0 1 0 1 11"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <path
          d="M1 11C1 16.5 11 16.5 11 11C11 5.5 21 5.5 21 11"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        />
      </svg>
    </span>
  );
}

type Props = {
  to?: string;
  showWordmark?: boolean;
  extraClass?: string;
};

export function Logo({ to = "/", showWordmark = true, extraClass }: Props) {
  const logoClass = `logo-link inline-flex items-center gap-2${
    extraClass ? ` ${extraClass}` : ""
  }`;

  return (
    <Link
      to={to}
      className={logoClass}
      aria-label={showWordmark ? undefined : "pyeonhee home"}
    >
      <LogoMark />
      {showWordmark ? <span className="logo-wordmark">pyeonhee</span> : null}
    </Link>
  );
}
