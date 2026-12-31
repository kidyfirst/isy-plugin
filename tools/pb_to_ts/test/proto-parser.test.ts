import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { renderServiceSource } from '../src/cli/gen-service-files.ts';
import { parseProtoServices } from '../src/cli/proto-parser.ts';

describe('parseProtoServices', () => {
  it('parses package, service, http post paths, and plain gRPC methods', () => {
    const sampleProto = `
      syntax = "proto3";
      package admin.v1;

      service AdminService {
        rpc AdminLogin(AdminLoginRequest) returns (AdminLoginReply) {
          option (google.api.http) = {
            post: "/v1/admin/auth/login"
            body: "*"
          };
        }

        rpc ListJobs(job.v1.AdminListJobsRequest) returns (job.v1.AdminListJobsReply) {
          option (google.api.http) = {
            post: "/v1/admin/jobs/list"
            body: "*"
          };
        }

        rpc Ping(PingRequest) returns (PingReply);
      }
    `;

    const services = parseProtoServices(sampleProto, 'admin/v1/admin.proto');
    assert.equal(services.length, 1);

    const service = services[0];
    assert.ok(service !== undefined);
    assert.equal(service.packageName, 'admin.v1');
    assert.equal(service.serviceName, 'AdminService');
    assert.equal(service.methods.length, 3);

    assert.deepEqual(service.methods[0], {
      methodName: 'AdminLogin',
      requestType: 'AdminLoginRequest',
      requestPackage: 'admin.v1',
      responseType: 'AdminLoginReply',
      responsePackage: 'admin.v1',
      httpPostPath: '/v1/admin/auth/login',
    });
    assert.deepEqual(service.methods[1], {
      methodName: 'ListJobs',
      requestType: 'AdminListJobsRequest',
      requestPackage: 'job.v1',
      responseType: 'AdminListJobsReply',
      responsePackage: 'job.v1',
      httpPostPath: '/v1/admin/jobs/list',
    });
    assert.deepEqual(service.methods[2], {
      methodName: 'Ping',
      requestType: 'PingRequest',
      requestPackage: 'admin.v1',
      responseType: 'PingReply',
      responsePackage: 'admin.v1',
      httpPostPath: '/admin.v1.AdminService/Ping',
    });
  });

  it('renders strict TypeScript service code without any', () => {
    const services = parseProtoServices(
      `
      package admin.v1;
      service AdminService {
        rpc AdminLogin(AdminLoginRequest) returns (AdminLoginReply) {
          option (google.api.http) = { post: "/v1/admin/auth/login" body: "*" };
        }
      }
      `,
      'admin/v1/admin.proto',
    );
    const service = services[0];
    assert.ok(service !== undefined);

    const output = renderServiceSource(service, '../proto/admin/v1/admin', '@isy/pb-to-ts');
    assert.ok(output.includes('export class AdminServiceHttpClient'));
    assert.ok(output.includes("'/v1/admin/auth/login'"));
    assert.ok(!/\bany\b/.test(output));
  });
});
