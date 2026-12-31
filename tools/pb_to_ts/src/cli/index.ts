#!/usr/bin/env node
/**
 * @fileoverview CLI entrypoint for pb-to-ts.
 * Pipeline: load config -> clone remote or read localDir -> run protoc (@protobuf-ts) -> generate Services TS.
 */

import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import { loadConfig } from './config.ts';
import { generateServiceFiles } from './gen-service-files.ts';

function resolveLocalBin(name: string): string | undefined {
  const cliDir = dirname(fileURLToPath(import.meta.url));
  // Works from both src/cli and dist/cli (both are 2 levels under tools/pb_to_ts).
  const candidate = resolve(cliDir, '..', '..', 'node_modules', '.bin', name);
  return existsSync(candidate) ? candidate : undefined;
}

function runProtoc(
  protoRootDir: string,
  includeDirs: readonly string[],
  protoFiles: readonly string[],
  protoOutDir: string,
): void {
  mkdirSync(protoOutDir, { recursive: true });
  const protocBin = resolveLocalBin('protoc') ?? 'protoc';
  const pluginBin = resolveLocalBin('protoc-gen-ts');

  const args: string[] = [
    `--ts_out=${protoOutDir}`,
    '--ts_opt=generate_dependencies',
    '--ts_opt=long_type_string',
    '--ts_opt=ts_nocheck',
    `--proto_path=${protoRootDir}`,
  ];
  if (pluginBin !== undefined) {
    args.unshift(`--plugin=protoc-gen-ts=${pluginBin}`);
  }
  for (const inc of includeDirs) {
    args.push(`--proto_path=${inc}`);
  }
  args.push(...protoFiles);

  execFileSync(protocBin, args, {
    stdio: 'inherit',
  });
}

function main(): void {
  const { values } = parseArgs({
    options: {
      config: {
        type: 'string',
        short: 'c',
        default: 'pb-to-ts.config.json',
      },
      'services-only': {
        type: 'boolean',
        default: false,
      },
    },
  });

  const configPath = resolve(values.config ?? 'pb-to-ts.config.json');
  const configDir = dirname(configPath);
  const config = loadConfig(configPath);

  let protoRootDir = '';
  let tempCloneDir: string | undefined;

  try {
    if (config.remote !== undefined) {
      tempCloneDir = mkdtempSync(join(tmpdir(), 'pb-to-ts-'));
      const branch = config.branch ?? 'main';
      execFileSync(
        'git',
        ['clone', '--depth', '1', '--branch', branch, config.remote, tempCloneDir],
        { stdio: 'inherit' },
      );
      protoRootDir = tempCloneDir;
    } else if (config.localDir !== undefined) {
      protoRootDir = resolve(configDir, config.localDir);
      if (!existsSync(protoRootDir)) {
        throw new Error(`Configured localDir does not exist: ${protoRootDir}`);
      }
    }

    const protoOutDir = resolve(configDir, config.protoOutDir);
    const serviceOutDir = resolve(configDir, config.serviceOutDir);
    const includeDirs = (config.includeDirs ?? []).map((dir) => resolve(configDir, dir));

    if (!values['services-only']) {
      runProtoc(protoRootDir, includeDirs, config.fileList, protoOutDir);
    }

    const generated = generateServiceFiles({
      protoRootDir,
      protoFiles: config.fileList,
      protoOutDir,
      serviceOutDir,
      runtimeImportPath: config.runtimeImportPath ?? '@isy/pb-to-ts',
    });

    process.stdout.write(`pb-to-ts generated ${String(generated.length)} service file(s).\n`);
  } finally {
    if (tempCloneDir !== undefined) {
      rmSync(tempCloneDir, { recursive: true, force: true });
    }
  }
}

main();
