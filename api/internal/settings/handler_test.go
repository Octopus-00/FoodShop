package settings

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type handlerServiceStub struct {
	current SellerSettings
	updates int
	logos   int
}

func (s *handlerServiceStub) Get(context.Context) (SellerSettings, error) { return s.current, nil }
func (s *handlerServiceStub) Update(_ context.Context, input UpdateSellerSettingsInput) (SellerSettings, error) {
	s.updates++
	s.current.LegalName = input.LegalName
	return s.current, nil
}
func (s *handlerServiceStub) ReplaceLogo(context.Context, io.Reader) (SellerSettings, error) {
	s.logos++
	return s.current, nil
}

func TestHandlerReplaceLogoStrictMultipart(t *testing.T) {
	tests := []struct {
		name     string
		parts    []multipartPart
		status   int
		maxBytes bool
		calls    int
	}{
		{name: "one file", parts: []multipartPart{{field: "file", filename: "logo.png", content: "png"}}, status: 200, calls: 1},
		{name: "unknown field", parts: []multipartPart{{field: "other", filename: "logo.png", content: "png"}}, status: 400},
		{name: "multiple files", parts: []multipartPart{{field: "file", filename: "one.png", content: "png"}, {field: "file", filename: "two.png", content: "png"}}, status: 400},
		{name: "path filename", parts: []multipartPart{{field: "file", filename: "../../logo.png", content: "png"}}, status: 400},
		{name: "oversized body", parts: []multipartPart{{field: "file", filename: "logo.png"}}, status: 413, maxBytes: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &handlerServiceStub{}
			handler := NewHandler(service)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			for _, part := range test.parts {
				field, err := writer.CreateFormFile(part.field, part.filename)
				if err != nil {
					t.Fatal(err)
				}
				content := []byte(part.content)
				if test.maxBytes {
					content = bytes.Repeat([]byte{'x'}, maxLogoRequest+1)
				}
				if _, err = field.Write(content); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPut, "/admin/settings/seller/logo", &body)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			response := httptest.NewRecorder()
			handler.ReplaceLogo(response, request)
			if response.Code != test.status || service.logos != test.calls {
				t.Fatalf("code=%d logos=%d", response.Code, service.logos)
			}
		})
	}
}

type multipartPart struct{ field, filename, content string }

func (s *handlerServiceStub) RemoveLogo(context.Context) (SellerSettings, error) {
	return s.current, nil
}
func (s *handlerServiceStub) GetLogo(context.Context) (LogoImage, error) {
	return LogoImage{}, ErrSellerSettingsNotFound
}

func TestHandlerGetAndStrictUpdate(t *testing.T) {
	now := time.Date(2026, 9, 7, 10, 0, 0, 123456000, time.UTC)
	service := &handlerServiceStub{current: SellerSettings{LegalName: "FOODSHOP SARL", Address: "Place de l’ancien-port 4", PostalCode: "1800", Locality: "Vevey", Country: "Suisse", Email: "info@foodshop.ch", Phone: "021 345 67 89", UpdatedAt: now}}
	handler := NewHandler(service)
	w := httptest.NewRecorder()
	handler.Get(w, httptest.NewRequest(http.MethodGet, "/admin/settings/seller", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"uid":null`) || !strings.Contains(w.Body.String(), "Place de l’ancien-port 4") {
		t.Fatal(w.Body.String())
	}
	body := `{"legal_name":"Nouveau","address":"A","postal_code":"1","locality":"V","country":"CH","uid":null,"vat_number":null,"email":"a@b.ch","phone":"1","expected_updated_at":"2026-09-07T10:00:00.123456Z"}`
	w = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/admin/settings/seller", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	handler.Update(w, request)
	if w.Code != 200 || service.updates != 1 {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandlerRejectsUnknownDuplicateAndWrongContentType(t *testing.T) {
	handler := NewHandler(&handlerServiceStub{})
	tests := []struct {
		contentType, body string
		status            int
	}{{"text/plain", "{}", 415}, {"application/json", `{"legal_name":"a","legal_name":"b"}`, 400}, {"application/json", `{"unknown":1}`, 400}}
	for _, test := range tests {
		w := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPut, "/admin/settings/seller", strings.NewReader(test.body))
		request.Header.Set("Content-Type", test.contentType)
		handler.Update(w, request)
		if w.Code != test.status {
			t.Fatalf("code=%d attendu=%d", w.Code, test.status)
		}
	}
}
