/**
 * @fileoverview Strict loader and validator for pb-to-ts.config.json.
 */

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

export interface PbToTsConfig {
  readonly remote?: string;
  readonly branch?: string;
  readonly localDir?: string;
  readonly includeDirs?: readonly string[];
  readonly fileList: readonly string[];
  readonly protoOutDir: string;
  readonly serviceOutDir: string;
  readonly runtimeImportPath?: string;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readOptionalString(record: Record<string, unknown>, key: string): string | undefined {
  const value = record[key];
  if (value === undefined) {
    return undefined;
  }
  if (typeof value !== 'string' || value.trim().length === 0) {
    throw new Error(`Invalid config field "${key}": expected non-empty string.`);
  }
  return value.trim();
}

function readRequiredString(record: Record<string, unknown>, key: string): string {
  const value = readOptionalString(record, key);
  if (value === undefined) {
    throw new Error(`Missing required config field "${key}".`);
  }
  return value;
}

function readStringArray(
  record: Record<string, unknown>,
  key: string,
  required: boolean,
): readonly string[] {
  const value = record[key];
  if (value === undefined) {
    if (required) {
      throw new Error(`Missing required config field "${key}".`);
    }
    return [];
  }
  if (!Array.isArray(value)) {
    throw new Error(`Invalid config field "${key}": expected string array.`);
  }
  const result: string[] = [];
  for (const item of value) {
    if (typeof item !== 'string' || item.trim().length === 0) {
      throw new Error(`Invalid item in config field "${key}": expected non-empty string.`);
    }
    result.push(item.trim());
  }
  if (required && result.length === 0) {
    throw new Error(`Config field "${key}" must contain at least one proto file.`);
  }
  return result;
}

export function loadConfig(configPath: string): PbToTsConfig {
  const absPath = resolve(configPath);
  const rawText = readFileSync(absPath, 'utf8');
  const parsed: unknown = JSON.parse(rawText);
  if (!isRecord(parsed)) {
    throw new Error(`Config file ${absPath} must contain a JSON object.`);
  }

  const remote = readOptionalString(parsed, 'remote');
  const branch = readOptionalString(parsed, 'branch');
  const localDir = readOptionalString(parsed, 'localDir');
  if (remote === undefined && localDir === undefined) {
    throw new Error('Config must specify either "remote" (git repository) or "localDir".');
  }

  const runtimeImportPath = readOptionalString(parsed, 'runtimeImportPath');
  const config: PbToTsConfig = {
    ...(remote !== undefined ? { remote } : {}),
    ...(branch !== undefined ? { branch } : {}),
    ...(localDir !== undefined ? { localDir } : {}),
    includeDirs: readStringArray(parsed, 'includeDirs', false),
    fileList: readStringArray(parsed, 'fileList', true),
    protoOutDir: readRequiredString(parsed, 'protoOutDir'),
    serviceOutDir: readRequiredString(parsed, 'serviceOutDir'),
    ...(runtimeImportPath !== undefined ? { runtimeImportPath } : {}),
  };
  return config;
}
