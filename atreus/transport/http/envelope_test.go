package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	"google.golang.org/protobuf/encoding/protowire"
)

func TestEnvelopeJSONSuccessAndError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/test", nil)
	rec := httptest.NewRecorder()
	if err := EnvelopeResponseEncoder(rec, req, map[string]string{"hello": "world"}); err != nil {
		t.Fatalf("EnvelopeResponseEncoder: %v", err)
	}
	var env struct {
		Code int32             `json:"code"`
		Msg  string            `json:"msg"`
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Code != 0 || env.Msg != "success" || env.Data["hello"] != "world" {
		t.Fatalf("unexpected envelope: %+v", env)
	}

	errRec := httptest.NewRecorder()
	EnvelopeErrorEncoder(errRec, req, kerrors.Unauthorized("MISSING_BEARER_TOKEN", "no auth"))
	var errEnv struct {
		Code int32  `json:"code"`
		Msg  string `json:"msg"`
		Data any    `json:"data"`
	}
	if err := json.Unmarshal(errRec.Body.Bytes(), &errEnv); err != nil {
		t.Fatalf("unmarshal error envelope: %v", err)
	}
	if errEnv.Code != CodeNoAuth || errEnv.Msg != "no auth" || errEnv.Data != nil {
		t.Fatalf("unexpected error envelope: %+v", errEnv)
	}
}

func TestEnvelopeProtoWireRoundTrip(t *testing.T) {
	raw := encodeProtoEnvelope(1003001, "job not found", []byte("abc"))
	var gotCode int32
	var gotMsg string
	var gotData []byte
	for len(raw) > 0 {
		num, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			t.Fatalf("ConsumeTag error")
		}
		raw = raw[n:]
		switch num {
		case 1:
			v, m := protowire.ConsumeVarint(raw)
			if typ != protowire.VarintType || m < 0 {
				t.Fatalf("bad code field")
			}
			gotCode = int32(v)
			raw = raw[m:]
		case 2:
			s, m := protowire.ConsumeString(raw)
			if m < 0 {
				t.Fatalf("bad msg field")
			}
			gotMsg = s
			raw = raw[m:]
		case 3:
			b, m := protowire.ConsumeBytes(raw)
			if m < 0 {
				t.Fatalf("bad data field")
			}
			gotData = b
			raw = raw[m:]
		}
	}
	if gotCode != 1003001 || gotMsg != "job not found" || string(gotData) != "abc" {
		t.Fatalf("unexpected decoded proto envelope: code=%d msg=%q data=%q", gotCode, gotMsg, gotData)
	}
}
