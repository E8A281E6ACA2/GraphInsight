package httpserver

import (
	"errors"
	"graphinsight/go-backend/internal/adminstore"
	"strings"
	"testing"
)

func TestRetrievalModeParser(t *testing.T) {
	valid := `{"value":"hybrid","expected_version":7}`
	for _, media := range []string{"application/json", "Application/JSON", `application/json; CHARSET="UTF-8"`, `application/json; charset=utf-8`} {
		t.Run(media, func(t *testing.T) {
			in, err := ParseRetrievalModeInput([]string{media}, []byte(valid))
			if err != nil || in.Value != "hybrid" || in.ExpectedVersion != 7 {
				t.Fatal("valid request rejected")
			}
		})
	}
	for i, body := range []string{"", `null`, `[]`, `{"value":"hybrid"}`, `{"value":"hybrid","expected_version":7.0}`, `{"value":"hybrid","expected_version":7e0}`, `{"value":"hybrid","expected_version":"7"}`, `{"value":"hybrid","expected_version":0}`, `{"value":"hybrid","expected_version":2147483648}`, `{"value":"hybrid","expected_version":null}`, `{"value":"hybrid","expected_version":7,"value":"vector"}`, `{"Value":"hybrid","expected_version":7}`, valid + ` {}`, strings.Replace(valid, "hybrid", "HYBRID", 1), string([]byte{'{', 0xff, '}'})} {
		t.Run(string(rune('A'+i)), func(t *testing.T) {
			_, err := ParseRetrievalModeInput([]string{"application/json"}, []byte(body))
			assertRetrievalBodyError(t, err)
		})
	}
	for _, fields := range [][]string{nil, {""}, {"text/plain"}, {"application/problem+json"}, {"application/json", "application/json"}, {"application/json, application/json"}, {"application/json; charset=utf-8; CHARSET=utf-8"}, {`application/json; charset=" utf-8 "`}, {"application/json; x=y"}, {"application/json; charset"}} {
		_, err := ParseRetrievalModeInput(fields, []byte(valid))
		assertRetrievalBodyError(t, err)
	}
}
func assertRetrievalBodyError(t *testing.T, err error) {
	t.Helper()
	var e *adminstore.RetrievalModeError
	if !errors.As(err, &e) || e.Status != 400 || e.Code != "INVALID_BODY" || e.Message != "请求体错误" {
		t.Fatal("incorrect safe body error")
	}
}

type retrievalUnreadable struct{ reads int }

func (r *retrievalUnreadable) Read([]byte) (int, error) {
	r.reads++
	return (0), errors.New("synthetic private reader failure")
}
func TestRetrievalModeGate(t *testing.T) {
	r := &retrievalUnreadable{}
	_, err := ParseRetrievalModeRequest(false, []string{"text/plain"}, r)
	var e *adminstore.RetrievalModeError
	if !errors.As(err, &e) || e.Code != "ADMIN_STORE_UNAVAILABLE" || r.reads != 0 {
		t.Fatal("gate read body or returned incorrect outcome")
	}
}
