import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "react-router";
import { ArrowLeftIcon } from "../icons/ArrowLeftIcon";
import { Logo } from "../icons/Logo";
import { Container } from "./Container";
import { Hamburger } from "./Hamburger";
import { MenuIsland, MenuOverlay } from "./MenuIsland";

function isFeedBackTarget(target: string): boolean {
  const [base] = target.split("?");
  return (
    base === "/" ||
    base === "/work" ||
    base === "/for-sale" ||
    base === "/services"
  );
}

function detailBackTo(pathname: string, state: unknown): string | null {
  const isDetail =
    /^\/work\/[^/]+$/.test(pathname) ||
    /^\/for-sale\/[^/]+$/.test(pathname) ||
    /^\/services\/[^/]+$/.test(pathname);
  if (!isDetail) return null;

  if (
    typeof state === "object" &&
    state !== null &&
    "backTo" in state &&
    typeof state.backTo === "string" &&
    isFeedBackTarget(state.backTo)
  ) {
    return state.backTo;
  }

  if (/^\/work\/[^/]+$/.test(pathname)) return "/work";
  if (/^\/for-sale\/[^/]+$/.test(pathname)) return "/for-sale";
  return "/services";
}

export function Navbar() {
  const [open, setOpen] = useState(false);
  const { pathname, search, state } = useLocation();
  const locationKey = `${pathname}${search}`;

  const [prevLocationKey, setPrevLocationKey] = useState(locationKey);
  if (locationKey !== prevLocationKey) {
    setPrevLocationKey(locationKey);
    setOpen(false);
  }

  const dropdownRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const backTo = detailBackTo(pathname, state);

  useEffect(() => {
    if (!open) return;

    const onPointerDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (dropdownRef.current?.contains(target)) return;
      setOpen(false);
    };

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };

    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  return (
    <>
      <header className="relative">
        <Container extraClass="flex h-14 items-center justify-between">
          {backTo ? (
            <Link
              to={backTo}
              className="icon-link inline-flex shrink-0 items-center"
              aria-label="Back to latest posts"
            >
              <ArrowLeftIcon />
            </Link>
          ) : (
            <Logo to="/" showWordmark={false} />
          )}

          <nav className="flex items-center gap-[18px]" aria-label="Main">
            <div className="relative" ref={dropdownRef}>
              <Hamburger
                ref={triggerRef}
                open={open}
                onToggle={() => setOpen((v) => !v)}
                extraClass="relative z-71"
              />

              <MenuIsland open={open} onClose={() => setOpen(false)} />
            </div>
          </nav>
        </Container>
      </header>

      <MenuOverlay open={open} onClose={() => setOpen(false)} />
    </>
  );
}
