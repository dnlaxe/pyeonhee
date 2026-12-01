import type { Ref } from "react";
import styles from "./Hamburger.module.css";

type Props = {
  open: boolean;
  onToggle: () => void;
  extraClass?: string;
  ref?: Ref<HTMLButtonElement>;
};

export function Hamburger({ open, onToggle, extraClass, ref }: Props) {
  return (
    <button
      ref={ref}
      type="button"
      className={`${styles.hb} ${styles.hbToX}${extraClass ? ` ${extraClass}` : ""}`}
      aria-label="Menu"
      aria-expanded={open}
      aria-controls="site-menu"
      onClick={onToggle}
    >
      <span className={styles.hbBars} aria-hidden="true">
        <span />
        <span />
        <span />
      </span>
    </button>
  );
}
