package http

import (
	"encoding/json"
	"net/http"
	"strings"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

const (
	CodeOK                 int32 = 0
	CodeBadRequest         int32 = 400
	CodeForbidden          int32 = 403
	CodeNotFound           int32 = 404
	CodeInternalError      int32 = 500
	CodeNoAuth             int32 = 502
	CodeServiceUnavailable int32 = 503

	SuccessMessage   = "success"
	protoContentType = "application/proto"
)

var reasonToCode = map[string]int32{
	"MISSING_BEARER_TOKEN":  CodeNoAuth,
	"INVALID_BEARER_TOKEN":  CodeNoAuth,
	"INVALID_CREDENTIALS":   1001001,
	"TOKEN_EXPIRED":         1001002,
	"DEVICE_CODE_PENDING":   1001003,
	"DEVICE_CODE_EXPIRED":   1001004,
	"USER_NOT_FOUND":        1001005,
	"INVALID_AGENT_ID":      1002001,
	"SKILL_NOT_FOUND":       1002002,
	"AGENT_NOT_FOUND":       1002003,
	"JOB_NOT_FOUND":         1003001,
	"INVALID_JOB_STATUS":    1003002,
	"DUPLICATE_JOB":         1003003,
	"CHANNEL_NOT_SUPPORTED": 1004001,
	"DELIVERY_FAILED":       1004002,
	"ADMIN_FORBIDDEN":       2001002,
	"ADMIN_NOT_FOUND":       2001003,
	"ADMIN_ALREADY_EXISTS":  2001004,
}

type jsonEnvelope struct {
	Code int32           `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// encodeProtoEnvelope encodes common.v1.ApiEnvelope { int32 code=1; string msg=2; bytes data=3; }
// without importing idl into atreus.
func encodeProtoEnvelope(code int32, msg string, data []byte) []byte {
	var b []byte
	if code != 0 {
		b = protowire.AppendTag(b, 1, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(uint32(code)))
	}
	if msg != "" {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendString(b, msg)
	}
	if len(data) > 0 {
		b = protowire.AppendTag(b, 3, protowire.BytesType)
		b = protowire.AppendBytes(b, data)
	}
	return b
}

func wantsProto(r *http.Request) bool {
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, protoContentType) {
		return true
	}
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	return strings.Contains(ct, protoContentType)
}

func mapErrorCode(se *kerrors.Error) int32 {
	if se == nil {
		return CodeInternalError
	}
	if mapped, ok := reasonToCode[se.Reason]; ok {
		return mapped
	}
	switch se.Code {
	case http.StatusUnauthorized:
		return CodeNoAuth
	case http.StatusBadRequest:
		return CodeBadRequest
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusServiceUnavailable:
		return CodeServiceUnavailable
	default:
		return CodeInternalError
	}
}

func marshalDataJSON(v any) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage("null"), nil
	}
	if msg, ok := v.(proto.Message); ok {
		raw, err := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(msg)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(raw), nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// EnvelopeResponseEncoder wraps every successful HTTP response in {code: 0, msg: "success", data: <payload>}.
func EnvelopeResponseEncoder(w http.ResponseWriter, r *http.Request, v any) error {
	if v == nil {
		v = struct{}{}
	}
	if wantsProto(r) {
		var payload []byte
		if msg, ok := v.(proto.Message); ok {
			b, err := proto.Marshal(msg)
			if err != nil {
				return err
			}
			payload = b
		}
		w.Header().Set("Content-Type", protoContentType)
		w.WriteHeader(http.StatusOK)
		_, err := w.Write(encodeProtoEnvelope(CodeOK, SuccessMessage, payload))
		return err
	}

	dataJSON, err := marshalDataJSON(v)
	if err != nil {
		return err
	}
	body, err := json.Marshal(jsonEnvelope{
		Code: CodeOK,
		Msg:  SuccessMessage,
		Data: dataJSON,
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(body)
	return err
}

// EnvelopeErrorEncoder wraps every HTTP error in {code: <ErrorCode>, msg: <message>, data: null}.
func EnvelopeErrorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	se := kerrors.FromError(err)
	httpStatus := int(se.Code)
	if httpStatus < 100 || httpStatus >= 600 {
		httpStatus = http.StatusInternalServerError
	}
	code := mapErrorCode(se)
	msg := se.Message
	if msg == "" {
		msg = err.Error()
	}

	if wantsProto(r) {
		w.Header().Set("Content-Type", protoContentType)
		w.WriteHeader(httpStatus)
		_, _ = w.Write(encodeProtoEnvelope(code, msg, nil))
		return
	}

	body, mErr := json.Marshal(jsonEnvelope{
		Code: code,
		Msg:  msg,
		Data: json.RawMessage("null"),
	})
	if mErr != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(httpStatus)
	_, _ = w.Write(body)
}
