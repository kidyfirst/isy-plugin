'use client';

import { ROLE_PRESETS, useAdminSession } from '@/components/admin-session-provider';
import { Button } from '@/components/ui/button';
import { type AdminPermission, hasPermission } from '@/lib/auth';
import { Briefcase, Cpu, LayoutDashboard, ScrollText, ShieldCheck, Users } from 'lucide-react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import type * as React from 'react';
import { useEffect } from 'react';

interface NavItem {
  readonly href: string;
  readonly label: string;
  readonly permission: AdminPermission;
  readonly icon: React.ReactNode;
}

const NAV_ITEMS: readonly NavItem[] = [
  {
    href: '/',
    label: '总览',
    permission: 'job:read',
    icon: <LayoutDashboard className="h-4 w-4" />,
  },
  {
    href: '/jobs',
    label: '职位管理',
    permission: 'job:read',
    icon: <Briefcase className="h-4 w-4" />,
  },
  {
    href: '/users',
    label: '用户画像',
    permission: 'user:read',
    icon: <Users className="h-4 w-4" />,
  },
  {
    href: '/agents',
    label: 'Agent 注册表',
    permission: 'agent:read',
    icon: <Cpu className="h-4 w-4" />,
  },
  {
    href: '/accounts',
    label: '账号与权限',
    permission: 'rbac:manage',
    icon: <ShieldCheck className="h-4 w-4" />,
  },
  {
    href: '/audit-logs',
    label: '审计日志',
    permission: 'audit:read',
    icon: <ScrollText className="h-4 w-4" />,
  },
];

export default function DashboardLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const router = useRouter();
  const session = useAdminSession();

  useEffect(() => {
    if (session.ready && !session.authenticated) {
      router.replace('/login');
    }
  }, [session.ready, session.authenticated, router]);

  if (!session.ready || !session.authenticated) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-neutral-50 text-sm text-neutral-500">
        正在校验登录状态...
      </div>
    );
  }

  const visibleItems = NAV_ITEMS.filter((item) =>
    hasPermission(session.permissions, item.permission),
  );

  function handleLogout(): void {
    session.logout();
    router.replace('/login');
  }

  return (
    <div className="flex min-h-screen">
      <aside className="flex w-60 flex-col border-r border-neutral-200 bg-white">
        <div className="flex items-center gap-2.5 border-b border-neutral-200 px-5 py-4">
          <img src="/logo.svg" alt="it's you~" className="h-7 w-7 shrink-0" />
          <div>
            <div className="text-sm font-semibold tracking-tight">it&apos;s you~</div>
            <div className="text-xs text-neutral-500">isy 管理后台</div>
          </div>
        </div>
        <nav className="flex-1 space-y-1 p-3">
          {visibleItems.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className="flex items-center gap-2.5 rounded-md px-3 py-2 text-sm text-neutral-700 transition-colors hover:bg-neutral-100 hover:text-neutral-950"
            >
              {item.icon}
              <span>{item.label}</span>
            </Link>
          ))}
        </nav>
      </aside>
      <div className="flex flex-1 flex-col">
        <header className="flex h-14 items-center justify-between border-b border-neutral-200 bg-white px-6">
          <div className="text-xs text-neutral-500">
            当前用户：<span className="font-medium text-neutral-800">{session.username}</span>（
            {ROLE_PRESETS[session.role].label}）
          </div>
          <Button size="sm" variant="outline" onClick={handleLogout}>
            退出登录
          </Button>
        </header>
        <main className="flex-1 p-6">{children}</main>
      </div>
    </div>
  );
}
