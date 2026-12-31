'use client';

import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  AdminListAgentsRequest,
  AdminUpsertAgentRequest,
  type AgentInfo,
} from '@/generated/proto/skill/v1/skill';
import { adminClient } from '@/lib/api';
import type * as React from 'react';
import { useCallback, useEffect, useState } from 'react';

export default function AgentsPage() {
  const [agents, setAgents] = useState<readonly AgentInfo[]>([]);
  const [agentId, setAgentId] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');

  const loadAgents = useCallback(async (): Promise<void> => {
    setLoading(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.listAgents(
        AdminListAgentsRequest.create({ includeDisabled: true }),
      );
      setAgents(reply.items);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载 Agent 列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAgents();
  }, [loadAgents]);

  async function handleAddAgent(event: React.FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    const id = agentId.trim().toLowerCase();
    if (!/^[a-z][a-z0-9_-]{1,31}$/.test(id) || displayName.trim().length === 0) {
      setErrorMsg('请输入合法的 agent_id 与显示名称。');
      return;
    }
    setErrorMsg('');
    try {
      await adminClient.upsertAgent(
        AdminUpsertAgentRequest.create({
          agentId: id,
          displayName: displayName.trim(),
          icon: 'plug',
          enabled: true,
          sortOrder: (agents.length + 1) * 10,
        }),
      );
      setAgentId('');
      setDisplayName('');
      await loadAgents();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '保存 Agent 失败');
    }
  }

  async function toggleEnabled(agent: AgentInfo): Promise<void> {
    try {
      await adminClient.upsertAgent(
        AdminUpsertAgentRequest.create({
          agentId: agent.agentId,
          displayName: agent.displayName,
          icon: agent.icon,
          enabled: !agent.enabled,
          sortOrder: agent.sortOrder,
        }),
      );
      await loadAgents();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '更新状态失败');
    }
  }

  return (
    <PermissionGate permission="agent:read" pageLabel="Agent 注册表">
      <div className="space-y-6">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">Agent 注册表</h1>
          <p className="text-sm text-neutral-500">
            开放式扩展任意 AI Agent 适配器，不写死 3+1（实时读写 agent_registry）
          </p>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>注册新 Agent</CardTitle>
            <CardDescription>
              agent_id 需符合 ^[a-z][a-z0-9_-]&#123;1,31&#125;$，如 gemini-cli、cursor
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleAddAgent} className="grid gap-3 md:grid-cols-3">
              <Input
                value={agentId}
                onChange={(e) => setAgentId(e.target.value)}
                placeholder="gemini-cli"
              />
              <Input
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="Gemini CLI"
              />
              <Button type="submit">新增 / 更新</Button>
            </form>
            {errorMsg.length > 0 ? <p className="mt-2 text-xs text-red-600">{errorMsg}</p> : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>已注册 Agent（{agents.length}）</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>agent_id</TableHead>
                  <TableHead>名称</TableHead>
                  <TableHead>排序</TableHead>
                  <TableHead>活跃用户</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={6} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : (
                  agents.map((agent) => (
                    <TableRow key={agent.agentId}>
                      <TableCell className="font-mono text-xs">{agent.agentId}</TableCell>
                      <TableCell className="font-medium">{agent.displayName}</TableCell>
                      <TableCell>{agent.sortOrder}</TableCell>
                      <TableCell>{agent.activeUsers}</TableCell>
                      <TableCell>
                        <Badge variant={agent.enabled ? 'success' : 'outline'}>
                          {agent.enabled ? '启用' : '停用'}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => void toggleEnabled(agent)}
                        >
                          {agent.enabled ? '停用' : '启用'}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </PermissionGate>
  );
}
