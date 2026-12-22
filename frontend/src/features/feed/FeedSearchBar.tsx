import { useRef, useState } from "react";
import { suggestedSearches } from "../../config";
import {
  BagIcon,
  BriefcaseIcon,
  GridIcon,
  SparkleIcon,
  UsersIcon,
} from "../../shared";
import { listingKindLabel, type FeedKindFilter } from "../listings/types";
import { parseKindParam } from "./feedFilters";
import styles from "./FeedSearchBar.module.css";

const KIND_OPTIONS = [
  { value: "", label: "All", Icon: GridIcon },
  { value: "work", label: listingKindLabel.work, Icon: BriefcaseIcon },
  { value: "for-sale", label: listingKindLabel["for-sale"], Icon: BagIcon },
  { value: "service", label: listingKindLabel.service, Icon: UsersIcon },
] as const;

type Props = {
  kind: FeedKindFilter;
  query: string;
  onKindChange: (kind: FeedKindFilter) => void;
  onQueryChange: (query: string) => void;
  onSuggestionSelect: (query: string) => void;
};

export function FeedSearchBar({
  kind,
  query,
  onKindChange,
  onQueryChange,
  onSuggestionSelect,
}: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const barRef = useRef<HTMLElement>(null);
  const searchBarRef = useRef<HTMLFormElement>(null);
  const pillsBarRef = useRef<HTMLDivElement>(null);
  const [draft, setDraft] = useState(query);
  const [prevQuery, setPrevQuery] = useState(query);

  if (query !== prevQuery) {
    setPrevQuery(query);
    setDraft(query);
  }

  function scrollToFeedTop() {
    const bar = barRef.current;
    const searchBar = searchBarRef.current;
    const pillsBar = pillsBarRef.current;
    if (!bar || !searchBar || !pillsBar) return;
    const offset =
      getComputedStyle(bar).position === "sticky"
        ? pillsBar.getBoundingClientRect().bottom -
          searchBar.getBoundingClientRect().bottom
        : searchBar.getBoundingClientRect().top < 0
          ? bar.getBoundingClientRect().top
          : 0;
    if (offset >= 0) return;
    const reduced = window.matchMedia(
      "(prefers-reduced-motion: reduce)",
    ).matches;
    window.scrollTo({
      top: Math.max(0, window.scrollY + offset),
      behavior: reduced ? "auto" : "smooth",
    });
  }

  return (
    <>
      <search ref={barRef} className={styles.bar}>
        <div className={styles.inner}>
          <fieldset className={styles.kindRadios}>
            <legend className="sr-only">Filter by type</legend>
            {KIND_OPTIONS.map(({ value, label, Icon }) => (
              <label key={value || "all"} className={styles.kindRadio}>
                <input
                  type="radio"
                  name="kind-mobile"
                  value={value}
                  checked={kind === value}
                  onClick={scrollToFeedTop}
                  onChange={() => onKindChange(value)}
                  className="sr-only"
                />
                <Icon size={18} strokeWidth={1.75} />
                <span>{label}</span>
              </label>
            ))}
          </fieldset>

          <form
            ref={searchBarRef}
            className={styles.searchBar}
            onSubmit={(e) => {
              e.preventDefault();
              onQueryChange(draft);
              inputRef.current?.blur();
              scrollToFeedTop();
            }}
          >
            <label htmlFor="latest-kind" className="sr-only">
              Filter by type
            </label>
            <select
              id="latest-kind"
              name="kind"
              className={`select-input ${styles.kindSelect}`}
              value={kind}
              onChange={(e) => {
                onKindChange(parseKindParam(e.target.value));
                scrollToFeedTop();
              }}
            >
              {KIND_OPTIONS.map((opt) => (
                <option key={opt.value || "all"} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>

            <span className={styles.divider} aria-hidden />

            <label htmlFor="latest-search" className="sr-only">
              Search posts
            </label>
            <input
              ref={inputRef}
              id="latest-search"
              type="search"
              name="q"
              placeholder="What are you looking for?"
              autoComplete="off"
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
              enterKeyHint="search"
              className={styles.searchInput}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
            />

            {draft.length > 0 ? (
              <button
                type="button"
                className={styles.clearBtn}
                aria-label="Clear search"
                onClick={(e) => {
                  setDraft("");
                  onQueryChange("");
                  scrollToFeedTop();
                  if (e.detail === 0) inputRef.current?.focus();
                }}
              >
                <svg
                  width="15"
                  height="15"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  aria-hidden
                >
                  <path d="M18 6 6 18" />
                  <path d="m6 6 12 12" />
                </svg>
              </button>
            ) : null}

            <button
              type="submit"
              className={styles.searchBtn}
              aria-label="Search"
            >
              <svg
                width="18"
                height="18"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden
              >
                <circle cx="11" cy="11" r="7" />
                <path d="m20 20-3.5-3.5" />
              </svg>
            </button>
          </form>
        </div>
      </search>

      <div ref={pillsBarRef} className={styles.pillsBar}>
        <div className={styles.inner}>
          <div className={styles.pills} aria-label="Suggested searches">
            <span className={styles.pillsIcon} aria-hidden>
              <SparkleIcon />
            </span>
            {suggestedSearches.map((word) => (
              <button
                key={word}
                type="button"
                className={styles.pill}
                onClick={() => {
                  setDraft(word);
                  onSuggestionSelect(word);
                  inputRef.current?.blur();
                }}
              >
                {word}
              </button>
            ))}
          </div>
        </div>
      </div>
    </>
  );
}
