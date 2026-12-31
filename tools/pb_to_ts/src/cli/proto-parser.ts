/**
 * @fileoverview Deterministic parser for proto3 service/rpc definitions and google.api.http paths.
 */

export interface ProtoRpcDescriptor {
  readonly methodName: string;
  readonly requestType: string;
  readonly requestPackage: string;
  readonly responseType: string;
  readonly responsePackage: string;
  readonly httpPostPath: string;
}

export interface ProtoServiceDescriptor {
  readonly packageName: string;
  readonly serviceName: string;
  readonly protoFile: string;
  readonly methods: readonly ProtoRpcDescriptor[];
}

function splitTypeAndPackage(
  fullName: string,
  defaultPackage: string,
): { readonly typeName: string; readonly packageName: string } {
  const trimmed = fullName.trim().replace(/^\./, '');
  const lastDot = trimmed.lastIndexOf('.');
  if (lastDot === -1) {
    return { typeName: trimmed, packageName: defaultPackage };
  }
  return {
    typeName: trimmed.slice(lastDot + 1),
    packageName: trimmed.slice(0, lastDot),
  };
}

function parseHttpPostPath(
  bodyBlock: string,
  packageName: string,
  serviceName: string,
  methodName: string,
): string {
  const postMatch = /post\s*:\s*"([^"]+)"/.exec(bodyBlock);
  if (postMatch?.[1] !== undefined) {
    return postMatch[1];
  }
  const prefix = packageName.length > 0 ? `${packageName}.${serviceName}` : serviceName;
  return `/${prefix}/${methodName}`;
}

function findMatchingBrace(source: string, openBraceIndex: number): number {
  let depth = 0;
  for (let i = openBraceIndex; i < source.length; i += 1) {
    const ch = source[i];
    if (ch === '{') {
      depth += 1;
    } else if (ch === '}') {
      depth -= 1;
      if (depth === 0) {
        return i;
      }
    }
  }
  return -1;
}

/**
 * Extracts all proto3 service and RPC declarations from a .proto file string.
 */
export function parseProtoServices(
  protoContent: string,
  protoFile: string,
): readonly ProtoServiceDescriptor[] {
  const stripped = protoContent.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/[^\n]*/g, '');

  const packageMatch = /^\s*package\s+([a-zA-Z0-9_.]+)\s*;/m.exec(stripped);
  const packageName = packageMatch?.[1] ?? '';

  const services: ProtoServiceDescriptor[] = [];
  const serviceRegex = /\bservice\s+([A-Za-z_][A-Za-z0-9_]*)\s*\{/g;
  let serviceMatch: RegExpExecArray | null = serviceRegex.exec(stripped);

  while (serviceMatch !== null) {
    const serviceName = serviceMatch[1];
    const openIdx = stripped.indexOf('{', serviceMatch.index);
    if (serviceName === undefined || openIdx === -1) {
      serviceMatch = serviceRegex.exec(stripped);
      continue;
    }
    const closeIdx = findMatchingBrace(stripped, openIdx);
    if (closeIdx === -1) {
      throw new Error(`Unclosed service block for "${serviceName}" in ${protoFile}`);
    }

    const body = stripped.slice(openIdx + 1, closeIdx);
    const methods: ProtoRpcDescriptor[] = [];
    const rpcRegex =
      /\brpc\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*([A-Za-z0-9_.]+)\s*\)\s*returns\s*\(\s*([A-Za-z0-9_.]+)\s*\)\s*([;{])/g;
    let rpcMatch: RegExpExecArray | null = rpcRegex.exec(body);

    while (rpcMatch !== null) {
      const methodName = rpcMatch[1];
      const reqTypeRaw = rpcMatch[2];
      const resTypeRaw = rpcMatch[3];
      const terminator = rpcMatch[4];
      let rpcBody = '';

      if (terminator === '{') {
        const rpcOpenIdx = rpcMatch.index + rpcMatch[0].length - 1;
        const rpcCloseIdx = findMatchingBrace(body, rpcOpenIdx);
        if (rpcCloseIdx === -1) {
          throw new Error(`Unclosed rpc block for "${methodName}" in ${protoFile}`);
        }
        rpcBody = body.slice(rpcOpenIdx + 1, rpcCloseIdx);
        rpcRegex.lastIndex = rpcCloseIdx + 1;
      }

      if (methodName !== undefined && reqTypeRaw !== undefined && resTypeRaw !== undefined) {
        const reqInfo = splitTypeAndPackage(reqTypeRaw, packageName);
        const resInfo = splitTypeAndPackage(resTypeRaw, packageName);
        methods.push({
          methodName,
          requestType: reqInfo.typeName,
          requestPackage: reqInfo.packageName,
          responseType: resInfo.typeName,
          responsePackage: resInfo.packageName,
          httpPostPath: parseHttpPostPath(rpcBody, packageName, serviceName, methodName),
        });
      }
      rpcMatch = rpcRegex.exec(body);
    }

    services.push({
      packageName,
      serviceName,
      protoFile,
      methods,
    });
    serviceMatch = serviceRegex.exec(stripped);
  }

  return services;
}
