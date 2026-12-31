'use client';

import { ROLE_PRESETS, useAdminSession } from '@/components/admin-session-provider';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { type AdminPermission, hasPermission } from '@/lib/auth';
import { ShieldAlert } from 'lucide-react';
import type * as React from 'react';

export interface PermissionGateProps {
  readonly permission: AdminPermission;
  readonly pageLabel: string;
  readonly children: React.ReactNode;
}

export function PermissionGate({ permission, pageLabel, children }: PermissionGateProps) {
  const session = useAdminSession();

  if (hasPermission(session.permissions, permission)) {
    return <>{children}</>;
  }

  const preset = ROLE_PRESETS[session.role];

  return (
    <Card className="max-w-lg">
      <CardHeader>
        <div className="flex items-center gap-2 text-amber-600">
          <ShieldAlert className="h-5 w-5" />
          <CardTitle>无权访问「{pageLabel}」</CardTitle>
        </div>
        <CardDescription>
          当前角色：{preset.label}（缺少权限点 <code>{permission}</code>）
        </CardDescription>
      </CardHeader>
      <CardContent className="text-sm text-neutral-600">
        请联系超级管理员调整账号角色。当前角色可访问：{preset.allowedPages.join('、')}。
      </CardContent>
    </Card>
  );
}
