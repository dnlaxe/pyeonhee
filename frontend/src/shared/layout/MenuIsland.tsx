import type { MouseEvent } from "react";
import { Link, useLocation } from "react-router";
import { navLinks } from "../../config";
import menu from "./MenuIsland.module.css";

type IslandProps = {
  open: boolean;
  onClose: () => void;
};

function isCurrentNavLink(path: string, pathname: string, search: string): boolean {
  if (path === "/") {
    return pathname === "/" && !new URLSearchParams(search).get("kind");
  }
  if (path.startsWith("/?kind=")) {
    return (
      pathname === "/" &&
      new URLSearchParams(search).get("kind") === path.slice("/?kind=".length)
    );
  }
  return pathname === path;
}

export function MenuIsland({ open, onClose }: IslandProps) {
  const { pathname, search } = useLocation();

  function handleClick(e: MouseEvent<HTMLAnchorElement>) {
    if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0) {
      onClose();
    }
  }

  return (
    <div
      id="site-menu"
      className={`${menu.island}${open ? ` ${menu.isOpen}` : ""}`}
      inert={!open}
    >
      <ul className={menu.list}>
        {navLinks.map((l) => {
          const isCurrent = isCurrentNavLink(l.path, pathname, search);
          return (
            <li key={l.path}>
              <Link
                to={l.path}
                aria-current={isCurrent ? "page" : undefined}
                className={`${menu.item}${l.accent ? ` ${menu.accentItem}` : ""}${l.primary ? ` ${menu.primaryItem}` : ""}`}
                onClick={handleClick}
              >
                {l.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

type OverlayProps = {
  open: boolean;
  onClose: () => void;
};

export function MenuOverlay({ open, onClose }: OverlayProps) {
  return (
    <div
      className={`${menu.overlay}${open ? ` ${menu.isOpen}` : ""}`}
      aria-hidden="true"
      onClick={onClose}
    />
  );
}
