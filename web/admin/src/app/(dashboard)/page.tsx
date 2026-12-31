'use client';

import { useAdminSession } from '@/components/admin-session-provider';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { AdminListJobsRequest } from '@/generated/proto/job/v1/job';
import { AdminListAgentsRequest, AdminListUsersRequest } from '@/generated/proto/skill/v1/skill';
import { adminClient } from '@/lib/api';
import { hasPermission } from '@/lib/auth';
import { useEffect, useState } from 'react';

export default function DashboardOverviewPage() {
  const session = useAdminSession();
  const [jobCount, setJobCount] = useState<string>('—');
  const [userCount, setUserCount] = useState<string>('—');
  const [agentCount, setAgentCount] = useState<string>('—');

  useEffect(() => {
    if (!session.authenticated) {
      return;
    }
    if (hasPermission(session.permissions, 'job:read')) {
      adminClient
        .listJobs(AdminListJobsRequest.create({ pageSize: 1, pageOffset: 0 }))
        .then((res) => setJobCount(String(res.total)))
        .catch(() => setJobCount('—'));
    }
    if (hasPermission(session.permissions, 'user:read')) {
      adminClient
        .listUsers(AdminListUsersRequest.create({ pageSize: 1, pageOffset: 0 }))
        .then((res) => setUserCount(String(res.total)))
        .catch(() => setUserCount('—'));
    }
    if (hasPermission(session.permissions, 'agent:read')) {
      adminClient
        .listAgents(AdminListAgentsRequest.create({ includeDisabled: true }))
        .then((res) => setAgentCount(String(res.total)))
        .catch(() => setAgentCount('—'));
    }
  }, [session.authenticated, session.permissions]);

  const metrics = [
    { label: '已录入职位', value: jobCount, hint: '来自 app/isy JobService' },
    { label: '注册用户数', value: userCount, hint: '来自 app/isy SkillService' },
    { label: '已注册 Agent', value: agentCount, hint: 'agent_registry 实时统计' },
  ];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">总览</h1>
        <p className="text-sm text-neutral-500">
          it&apos;s you~ (isy) 实时职位供给、用户技能画像与 Agent 注册概况
        </p>
      </div>
      <div className="grid gap-4 md:grid-cols-3">
        {metrics.map((metric) => (
          <Card key={metric.label}>
            <CardHeader className="pb-2">
              <CardDescription>{metric.label}</CardDescription>
              <CardTitle className="text-2xl">{metric.value}</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-xs text-neutral-500">{metric.hint}</p>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
