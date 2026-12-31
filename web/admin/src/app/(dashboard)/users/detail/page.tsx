'use client';

import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  AdminGetUserSkillProfileRequest,
  type SkillProfileItem,
} from '@/generated/proto/skill/v1/skill';
import type { SkillOriginKey } from '@/lib/admin-types';
import { adminClient } from '@/lib/api';
import { useSearchParams } from 'next/navigation';
import { Suspense, useEffect, useState } from 'react';

const ORIGIN_TABS: readonly { readonly key: SkillOriginKey; readonly label: string }[] = [
  { key: 'all', label: '全部来源' },
  { key: 'tool_action', label: '工具实操' },
  { key: 'user_prompt', label: '用户主动提起' },
  { key: 'assistant_output', label: '模型输出' },
];

function UserProfileDetailContent() {
  const searchParams = useSearchParams();
  const userId = searchParams.get('id') ?? '';
  const [originFilter, setOriginFilter] = useState<SkillOriginKey>('all');
  const [skills, setSkills] = useState<readonly SkillProfileItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    if (userId.length === 0) {
      return;
    }
    let cancelled = false;
    setLoading(true);
    setErrorMsg('');
    adminClient
      .getUserSkillProfile(
        AdminGetUserSkillProfileRequest.create({
          userId,
          windowDays: 30,
          originFilter: originFilter === 'all' ? '' : originFilter,
        }),
      )
      .then((res) => {
        if (!cancelled) {
          setSkills(res.topSkills);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setErrorMsg(err instanceof Error ? err.message : '加载用户画像失败');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [userId, originFilter]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">用户技能画像：{userId || '未指定'}</h1>
        <p className="text-sm text-neutral-500">
          按工具实操 / 用户主动提起 / 模型输出区分可信度权重（1.2 / 1.0 / 0.35）
        </p>
      </div>

      <div className="flex flex-wrap gap-2">
        {ORIGIN_TABS.map((tab) => (
          <Button
            key={tab.key}
            size="sm"
            variant={originFilter === tab.key ? 'default' : 'outline'}
            onClick={() => setOriginFilter(tab.key)}
          >
            {tab.label}
          </Button>
        ))}
      </div>

      <Card>
        <CardHeader>
          <CardTitle>能力关键词明细（{skills.length}）</CardTitle>
          <CardDescription>来自 app/admin → app/isy GetUserSkillProfile</CardDescription>
        </CardHeader>
        <CardContent>
          {errorMsg.length > 0 ? <p className="mb-3 text-xs text-red-600">{errorMsg}</p> : null}
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>关键词</TableHead>
                <TableHead>分类</TableHead>
                <TableHead>7日分 / 30日分</TableHead>
                <TableHead>主动 / 实操 / 模型</TableHead>
                <TableHead>来源 Agent</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {loading ? (
                <TableRow>
                  <TableCell colSpan={5} className="text-center text-neutral-500">
                    加载中...
                  </TableCell>
                </TableRow>
              ) : skills.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={5} className="text-center text-neutral-500">
                    暂无技能画像记录
                  </TableCell>
                </TableRow>
              ) : (
                skills.map((skill) => (
                  <TableRow key={skill.keyword}>
                    <TableCell className="font-medium">
                      {skill.keyword} {skill.pinned ? <Badge variant="warning">置顶</Badge> : null}
                    </TableCell>
                    <TableCell>{skill.category}</TableCell>
                    <TableCell>
                      {skill.score7D.toFixed(1)} / {skill.score30D.toFixed(1)}
                    </TableCell>
                    <TableCell className="text-xs text-neutral-600">
                      {skill.originBreakdown.user_prompt ?? 0} /{' '}
                      {skill.originBreakdown.tool_action ?? 0} /{' '}
                      {skill.originBreakdown.assistant_output ?? 0}
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1">
                        {Object.entries(skill.sourceBreakdown).map(([agent, count]) => (
                          <Badge key={`${skill.keyword}-${agent}`} variant="secondary">
                            {agent}: {count}
                          </Badge>
                        ))}
                      </div>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  );
}

export default function UserProfileDetailPage() {
  return (
    <PermissionGate permission="profile:read" pageLabel="用户技能画像">
      <Suspense fallback={<div className="text-sm text-neutral-500">加载用户画像中...</div>}>
        <UserProfileDetailContent />
      </Suspense>
    </PermissionGate>
  );
}
