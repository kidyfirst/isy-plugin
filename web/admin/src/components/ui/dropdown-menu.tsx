'use client';

import { cn } from '@/lib/utils';
import { MoreHorizontal } from 'lucide-react';
import Link from 'next/link';
import type * as React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

export interface DropdownMenuItem {
  readonly key: string;
  readonly label: string;
  readonly icon?: React.ReactNode;
  readonly href?: string;
  readonly onClick?: () => void;
  readonly disabled?: boolean;
  readonly danger?: boolean;
}

export interface RowActionsMenuProps {
  readonly items: readonly DropdownMenuItem[];
  readonly label?: string;
  readonly className?: string;
}

interface MenuCoords {
  readonly top: number;
  readonly left: number;
}

const MENU_WIDTH = 148;
const MENU_OFFSET = 4;

export function RowActionsMenu({ items, label = '更多操作', className }: RowActionsMenuProps) {
  const [open, setOpen] = useState(false);
  const [coords, setCoords] = useState<MenuCoords | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);

  const updatePosition = useCallback((): void => {
    const trigger = triggerRef.current;
    if (trigger === null) {
      return;
    }
    const rect = trigger.getBoundingClientRect();
    const estimatedHeight = items.length * 34 + 12;
    const spaceBelow = window.innerHeight - rect.bottom;
    const openUpward = spaceBelow < estimatedHeight + MENU_OFFSET && rect.top > estimatedHeight;
    const top = openUpward ? rect.top - estimatedHeight - MENU_OFFSET : rect.bottom + MENU_OFFSET;
    const left = Math.max(8, Math.min(rect.right - MENU_WIDTH, window.innerWidth - MENU_WIDTH - 8));
    setCoords({ top, left });
  }, [items.length]);

  useEffect(() => {
    if (!open) {
      return;
    }
    updatePosition();

    function handleOutsideClick(event: MouseEvent): void {
      const target = event.target as Node;
      if (triggerRef.current !== null && triggerRef.current.contains(target)) {
        return;
      }
      if (menuRef.current !== null && menuRef.current.contains(target)) {
        return;
      }
      setOpen(false);
    }
    function handleKeyDown(event: KeyboardEvent): void {
      if (event.key === 'Escape') {
        setOpen(false);
      }
    }
    function handleViewportChange(): void {
      updatePosition();
    }

    document.addEventListener('mousedown', handleOutsideClick);
    document.addEventListener('keydown', handleKeyDown);
    window.addEventListener('scroll', handleViewportChange, true);
    window.addEventListener('resize', handleViewportChange);
    return () => {
      document.removeEventListener('mousedown', handleOutsideClick);
      document.removeEventListener('keydown', handleKeyDown);
      window.removeEventListener('scroll', handleViewportChange, true);
      window.removeEventListener('resize', handleViewportChange);
    };
  }, [open, updatePosition]);

  if (items.length === 0) {
    return null;
  }

  return (
    <div className={cn('relative inline-flex', className)}>
      <button
        ref={triggerRef}
        type="button"
        aria-label={label}
        aria-expanded={open}
        aria-haspopup="menu"
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          'inline-flex h-8 w-8 items-center justify-center rounded-md border border-neutral-200 bg-white text-neutral-600 transition-colors',
          'hover:bg-neutral-100 hover:text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-neutral-900/15',
        )}
      >
        <MoreHorizontal className="h-4 w-4" />
      </button>

      {open && coords !== null && typeof document !== 'undefined'
        ? createPortal(
            <div
              ref={menuRef}
              role="menu"
              style={{
                position: 'fixed',
                top: coords.top,
                left: coords.left,
                width: MENU_WIDTH,
              }}
              className="z-[90] rounded-lg border border-neutral-200 bg-white p-1 shadow-lg"
            >
              {items.map((item) => {
                const baseClass = cn(
                  'flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-xs font-medium transition-colors',
                  item.disabled
                    ? 'cursor-not-allowed text-neutral-300'
                    : item.danger
                      ? 'text-red-600 hover:bg-red-50'
                      : 'text-neutral-700 hover:bg-neutral-100 hover:text-neutral-900',
                );
                if (item.href !== undefined && !item.disabled) {
                  return (
                    <Link
                      key={item.key}
                      href={item.href}
                      role="menuitem"
                      onClick={() => setOpen(false)}
                      className={baseClass}
                    >
                      {item.icon}
                      <span>{item.label}</span>
                    </Link>
                  );
                }
                return (
                  <button
                    key={item.key}
                    type="button"
                    role="menuitem"
                    disabled={item.disabled}
                    onClick={() => {
                      setOpen(false);
                      if (item.onClick !== undefined) {
                        item.onClick();
                      }
                    }}
                    className={baseClass}
                  >
                    {item.icon}
                    <span>{item.label}</span>
                  </button>
                );
              })}
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}
