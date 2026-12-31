/**
 * @fileoverview Cross-platform (Browser + Node.js) strict HTTP POST binary Protobuf transport.
 * Unwraps the unified ApiEnvelope { code, msg, data } returned by all Atreus HTTP microservices.
 */

export const PROTO_CONTENT_TYPE = 'application/proto';

export interface BinaryMessageCodec<TMessage> {
  toBinary(message: TMessage): Uint8Array;
  fromBinary(bytes: Uint8Array): TMessage;
}

export interface ApiEnvelope<TData> {
  readonly code: number;
  readonly msg: string;
  readonly data: TData;
}

export interface ProtoDebugEntry {
  readonly method: 'POST';
  readonly url: string;
  readonly path: string;
  readonly status: number;
  readonly durationMs: number;
  readonly requestBody: unknown;
  readonly requestBytes: number;
  readonly responseBody?: unknown;
  readonly responseBytes?: number;
  readonly errorText?: string;
}

export interface ProtoLogger {
  log(entry: ProtoDebugEntry): void;
}

export interface HttpProtoTransportConfig {
  readonly baseUrl: string;
  readonly getHeaders?: () => Readonly<Record<string, string>>;
  readonly fetchImpl?: typeof fetch;
  readonly credentials?: RequestCredentials;
  /**
   * Enables request/response body console logging.
   * Defaults to true in development environments (NODE_ENV === 'development' | 'dev').
   */
  readonly debug?: boolean;
  readonly logger?: ProtoLogger;
}

export interface ProtoCallOptions {
  readonly signal?: AbortSignal;
  readonly headers?: Readonly<Record<string, string>>;
}

export class ProtoHttpError extends Error {
  readonly status: number;
  readonly path: string;
  readonly bodyText: string;
  readonly code: number | undefined;
  readonly msg: string | undefined;

  constructor(status: number, path: string, bodyText: string, code?: number, msg?: string) {
    super(
      code !== undefined && msg !== undefined
        ? `API error ${String(code)}: ${msg} (${path})`
        : `Protobuf HTTP request failed: ${String(status)} ${path}`,
    );
    this.name = 'ProtoHttpError';
    this.status = status;
    this.path = path;
    this.bodyText = bodyText;
    this.code = code;
    this.msg = msg;
  }
}

interface RawProtoEnvelope {
  readonly code: number;
  readonly msg: string;
  readonly data: Uint8Array;
}

function readVarint(bytes: Uint8Array, startOffset: number): { value: number; nextOffset: number } {
  let result = 0;
  let shift = 0;
  let offset = startOffset;
  while (offset < bytes.length) {
    const byte = bytes[offset] ?? 0;
    offset += 1;
    result += (byte & 0x7f) * 2 ** shift;
    if ((byte & 0x80) === 0) {
      return { value: result | 0, nextOffset: offset };
    }
    shift += 7;
    if (shift > 35) {
      throw new Error('Malformed protobuf varint in ApiEnvelope');
    }
  }
  throw new Error('Truncated protobuf varint in ApiEnvelope');
}

/**
 * Decodes common.v1.ApiEnvelope { int32 code = 1; string msg = 2; bytes data = 3; }
 * with zero external runtime dependencies.
 */
export function decodeProtoEnvelope(bytes: Uint8Array): RawProtoEnvelope {
  let code = 0;
  let msg = '';
  let data: Uint8Array = new Uint8Array(0);
  let offset = 0;
  const decoder = new TextDecoder();

  while (offset < bytes.length) {
    const tag = readVarint(bytes, offset);
    offset = tag.nextOffset;
    const fieldNum = tag.value >>> 3;
    const wireType = tag.value & 0x07;

    if (wireType === 0) {
      const val = readVarint(bytes, offset);
      offset = val.nextOffset;
      if (fieldNum === 1) {
        code = val.value;
      }
    } else if (wireType === 2) {
      const len = readVarint(bytes, offset);
      offset = len.nextOffset;
      const end = offset + len.value;
      const slice = bytes.subarray(offset, end);
      offset = end;
      if (fieldNum === 2) {
        msg = decoder.decode(slice);
      } else if (fieldNum === 3) {
        data = slice;
      }
    } else {
      throw new Error(`Unsupported wire type ${String(wireType)} in ApiEnvelope`);
    }
  }

  return { code, msg, data };
}

/**
 * Encodes common.v1.ApiEnvelope for tests and mock servers.
 */
export function encodeProtoEnvelope(code: number, msg: string, data?: Uint8Array): Uint8Array {
  const parts: number[] = [];
  const pushVarint = (num: number): void => {
    let n = num >>> 0;
    while (n >= 0x80) {
      parts.push((n & 0x7f) | 0x80);
      n >>>= 7;
    }
    parts.push(n);
  };
  if (code !== 0) {
    pushVarint((1 << 3) | 0);
    pushVarint(code);
  }
  if (msg.length > 0) {
    const msgBytes = new TextEncoder().encode(msg);
    pushVarint((2 << 3) | 2);
    pushVarint(msgBytes.byteLength);
    for (const b of msgBytes) {
      parts.push(b);
    }
  }
  if (data !== undefined && data.byteLength > 0) {
    pushVarint((3 << 3) | 2);
    pushVarint(data.byteLength);
    for (const b of data) {
      parts.push(b);
    }
  }
  return new Uint8Array(parts);
}

interface GlobalProcessLike {
  readonly env?: Readonly<Record<string, string | undefined>>;
}

/**
 * Safely detects development mode across Browser bundlers (Next.js/Vite),
 * Node.js, Bun, and Deno without importing any Node-only built-in module.
 */
export function isDevEnvironment(): boolean {
  try {
    // Direct `process.env.NODE_ENV` access lets bundlers (Next.js/Vite) statically inline it.
    if (typeof process !== 'undefined' && process.env !== undefined) {
      const nodeEnv = process.env.NODE_ENV;
      if (nodeEnv === 'development' || nodeEnv === 'dev') {
        return true;
      }
      if (nodeEnv === 'production') {
        return false;
      }
    }
  } catch {
    // Ignore ReferenceError in strict non-Node runtimes.
  }
  const proc = (globalThis as { readonly process?: GlobalProcessLike }).process;
  const nodeEnv = proc?.env?.NODE_ENV;
  return nodeEnv === 'development' || nodeEnv === 'dev';
}

function nowMs(): number {
  const perf = (globalThis as { readonly performance?: { now(): number } }).performance;
  return perf !== undefined ? perf.now() : Date.now();
}

function createDefaultConsoleLogger(): ProtoLogger {
  return {
    log(entry: ProtoDebugEntry): void {
      const tag = `[pb-to-ts] ${entry.method} ${entry.path} (${String(entry.status)}, ${entry.durationMs.toFixed(1)}ms)`;
      const con = globalThis.console;
      if (typeof con.group === 'function' && typeof con.groupEnd === 'function') {
        con.group(tag);
        con.log(`request (${String(entry.requestBytes)} B):`, entry.requestBody);
        if (entry.errorText !== undefined) {
          con.error('error body:', entry.errorText);
        } else {
          con.log(`response (${String(entry.responseBytes ?? 0)} B):`, entry.responseBody);
        }
        con.groupEnd();
        return;
      }
      if (entry.errorText !== undefined) {
        con.error(tag, {
          request: entry.requestBody,
          requestBytes: entry.requestBytes,
          error: entry.errorText,
        });
      } else {
        con.log(tag, {
          request: entry.requestBody,
          requestBytes: entry.requestBytes,
          response: entry.responseBody,
          responseBytes: entry.responseBytes ?? 0,
        });
      }
    },
  };
}

/**
 * Executes HTTP POST calls carrying serialized binary Protobuf requests and
 * unwraps the unified { code, msg, data } ApiEnvelope response.
 */
export class HttpProtoTransport {
  private readonly baseUrl: string;
  private readonly getHeaders: (() => Readonly<Record<string, string>>) | undefined;
  private readonly fetchImpl: typeof fetch;
  private readonly credentials: RequestCredentials | undefined;
  private readonly debug: boolean;
  private readonly logger: ProtoLogger;

  constructor(config: HttpProtoTransportConfig) {
    this.baseUrl = config.baseUrl.replace(/\/+$/, '');
    this.getHeaders = config.getHeaders;
    this.fetchImpl = config.fetchImpl ?? ((input, init) => globalThis.fetch(input, init));
    this.credentials = config.credentials;
    this.debug = config.debug ?? isDevEnvironment();
    this.logger = config.logger ?? createDefaultConsoleLogger();
  }

  async post<TRequest, TResponse>(
    path: string,
    request: TRequest,
    requestCodec: BinaryMessageCodec<TRequest>,
    responseCodec: BinaryMessageCodec<TResponse>,
    options?: ProtoCallOptions,
  ): Promise<TResponse> {
    const normalizedPath = path.startsWith('/') ? path : `/${path}`;
    const url = `${this.baseUrl}${normalizedPath}`;
    const payloadBytes = requestCodec.toBinary(request);
    const bodyBuffer = new Uint8Array(payloadBytes);
    const startedAt = nowMs();

    const headers: Record<string, string> = {
      'Content-Type': PROTO_CONTENT_TYPE,
      Accept: PROTO_CONTENT_TYPE,
      ...(this.getHeaders !== undefined ? this.getHeaders() : {}),
      ...(options?.headers !== undefined ? options.headers : {}),
    };

    const init: RequestInit = {
      method: 'POST',
      headers,
      body: bodyBuffer,
    };
    if (this.credentials !== undefined) {
      init.credentials = this.credentials;
    }
    if (options?.signal !== undefined) {
      init.signal = options.signal;
    }

    const doFetch = this.fetchImpl;
    const response = await doFetch(url, init);
    const responseBytes = new Uint8Array(await response.arrayBuffer());
    const contentType = response.headers.get('content-type')?.toLowerCase() ?? '';

    if (contentType.includes(PROTO_CONTENT_TYPE)) {
      const envelope = decodeProtoEnvelope(responseBytes);
      if (!response.ok || envelope.code !== 0) {
        const errMsg = envelope.msg.length > 0 ? envelope.msg : 'request failed';
        if (this.debug) {
          this.logger.log({
            method: 'POST',
            url,
            path: normalizedPath,
            status: response.status,
            durationMs: nowMs() - startedAt,
            requestBody: request,
            requestBytes: bodyBuffer.byteLength,
            errorText: `[code=${String(envelope.code)}] ${errMsg}`,
          });
        }
        throw new ProtoHttpError(response.status, normalizedPath, errMsg, envelope.code, errMsg);
      }
      const decoded = responseCodec.fromBinary(envelope.data);
      if (this.debug) {
        this.logger.log({
          method: 'POST',
          url,
          path: normalizedPath,
          status: response.status,
          durationMs: nowMs() - startedAt,
          requestBody: request,
          requestBytes: bodyBuffer.byteLength,
          responseBody: { code: envelope.code, msg: envelope.msg, data: decoded },
          responseBytes: responseBytes.byteLength,
        });
      }
      return decoded;
    }

    if (!response.ok) {
      const errorText = new TextDecoder().decode(responseBytes);
      if (this.debug) {
        this.logger.log({
          method: 'POST',
          url,
          path: normalizedPath,
          status: response.status,
          durationMs: nowMs() - startedAt,
          requestBody: request,
          requestBytes: bodyBuffer.byteLength,
          errorText,
        });
      }
      throw new ProtoHttpError(response.status, normalizedPath, errorText);
    }

    const decoded = responseCodec.fromBinary(responseBytes);
    if (this.debug) {
      this.logger.log({
        method: 'POST',
        url,
        path: normalizedPath,
        status: response.status,
        durationMs: nowMs() - startedAt,
        requestBody: request,
        requestBytes: bodyBuffer.byteLength,
        responseBody: decoded,
        responseBytes: responseBytes.byteLength,
      });
    }
    return decoded;
  }
}
