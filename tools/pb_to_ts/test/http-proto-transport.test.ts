import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  type BinaryMessageCodec,
  HttpProtoTransport,
  PROTO_CONTENT_TYPE,
  type ProtoDebugEntry,
  ProtoHttpError,
  encodeProtoEnvelope,
} from '../src/runtime/http-proto-transport.ts';

interface SampleMessage {
  readonly value: string;
}

const sampleCodec: BinaryMessageCodec<SampleMessage> = {
  toBinary(message: SampleMessage): Uint8Array {
    return new TextEncoder().encode(message.value);
  },
  fromBinary(bytes: Uint8Array): SampleMessage {
    return { value: new TextDecoder().decode(bytes) };
  },
};

describe('HttpProtoTransport', () => {
  it('sends HTTP POST with binary protobuf payload and decodes response', async () => {
    let capturedUrl = '';
    let capturedMethod = '';
    let capturedContentType: string | null = null;
    let capturedAuth: string | null = null;
    let capturedBodyText = '';

    const mockFetch: typeof fetch = async (input, init) => {
      capturedUrl = String(input);
      capturedMethod = init?.method ?? '';
      const headers = new Headers(init?.headers);
      capturedContentType = headers.get('Content-Type');
      capturedAuth = headers.get('Authorization');
      if (init?.body instanceof Uint8Array) {
        capturedBodyText = new TextDecoder().decode(init.body);
      }
      return new Response(
        encodeProtoEnvelope(0, 'success', new TextEncoder().encode('ok-from-server')),
        {
          status: 200,
          headers: { 'Content-Type': PROTO_CONTENT_TYPE },
        },
      );
    };

    const transport = new HttpProtoTransport({
      baseUrl: 'https://admin.isy.local/',
      getHeaders: () => ({ Authorization: 'Bearer test-jwt' }),
      fetchImpl: mockFetch,
    });

    const reply = await transport.post(
      '/v1/admin/auth/me',
      { value: 'hello-proto' },
      sampleCodec,
      sampleCodec,
    );

    assert.equal(capturedUrl, 'https://admin.isy.local/v1/admin/auth/me');
    assert.equal(capturedMethod, 'POST');
    assert.equal(capturedContentType, PROTO_CONTENT_TYPE);
    assert.equal(capturedAuth, 'Bearer test-jwt');
    assert.equal(capturedBodyText, 'hello-proto');
    assert.equal(reply.value, 'ok-from-server');
  });

  it('throws typed ProtoHttpError on non-2xx responses', async () => {
    const mockFetch: typeof fetch = async () => new Response('unauthorized', { status: 401 });

    const transport = new HttpProtoTransport({
      baseUrl: 'https://admin.isy.local',
      fetchImpl: mockFetch,
    });

    await assert.rejects(
      async () => transport.post('/v1/admin/jobs/list', { value: 'x' }, sampleCodec, sampleCodec),
      (err: unknown) =>
        err instanceof ProtoHttpError && err.status === 401 && err.bodyText === 'unauthorized',
    );
  });

  it('invokes globalThis.fetch safely in browser-like environments with strict receiver checks', async () => {
    const originalFetch = globalThis.fetch;
    globalThis.fetch = function strictBrowserFetch(this: unknown): Promise<Response> {
      if (this !== globalThis) {
        return Promise.reject(
          new TypeError("Failed to execute 'fetch' on 'Window': Illegal invocation"),
        );
      }
      return Promise.resolve(new Response(new TextEncoder().encode('browser-ok'), { status: 200 }));
    } as typeof fetch;

    try {
      const transport = new HttpProtoTransport({ baseUrl: 'https://admin.isy.local' });
      const reply = await transport.post(
        '/v1/admin/auth/me',
        { value: 'ping' },
        sampleCodec,
        sampleCodec,
      );
      assert.equal(reply.value, 'browser-ok');
    } finally {
      globalThis.fetch = originalFetch;
    }
  });

  it('logs request and response bodies when debug is enabled and stays silent when disabled', async () => {
    const entries: ProtoDebugEntry[] = [];
    const mockFetch: typeof fetch = async () =>
      new Response(new TextEncoder().encode('decoded-reply'), { status: 200 });

    const debugTransport = new HttpProtoTransport({
      baseUrl: 'https://admin.isy.local',
      fetchImpl: mockFetch,
      debug: true,
      logger: {
        log(entry: ProtoDebugEntry): void {
          entries.push(entry);
        },
      },
    });
    await debugTransport.post(
      '/v1/admin/jobs/list',
      { value: 'req-data' },
      sampleCodec,
      sampleCodec,
    );

    assert.equal(entries.length, 1);
    assert.deepEqual(entries[0]?.requestBody, { value: 'req-data' });
    assert.deepEqual(entries[0]?.responseBody, { value: 'decoded-reply' });
    assert.equal(entries[0]?.status, 200);

    const silentTransport = new HttpProtoTransport({
      baseUrl: 'https://admin.isy.local',
      fetchImpl: mockFetch,
      debug: false,
      logger: {
        log(entry: ProtoDebugEntry): void {
          entries.push(entry);
        },
      },
    });
    await silentTransport.post(
      '/v1/admin/jobs/list',
      { value: 'req-data' },
      sampleCodec,
      sampleCodec,
    );
    assert.equal(entries.length, 1);
  });
});
