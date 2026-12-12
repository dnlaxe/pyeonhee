import styles from "./LogoPlaceholder.module.css";

type Props = {
  extraClass?: string;
};

export function LogoPlaceholder({ extraClass }: Props) {
  return (
    <svg
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden
      className={extraClass ? `${styles.svg} ${extraClass}` : styles.svg}
    >
      <rect className={styles.top} width="100" height="100" />
      <path
        className={styles.bottom}
        d="M0 50 C0 77.5 50 77.5 50 50 C50 22.5 100 22.5 100 50 V100 H0 Z"
      />
    </svg>
  );
}
