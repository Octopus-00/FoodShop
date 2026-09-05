package products_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/products"
)

type multipartPart struct {
	name, filename string
	data           []byte
	field          bool
}

func multipartRequest(t *testing.T, parts []multipartPart) (*http.Request, []byte) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, item := range parts {
		if item.field {
			if err := writer.WriteField(item.name, string(item.data)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		part, err := writer.CreateFormFile(item.name, item.filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body.Bytes()))
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.SetPathValue("id", "7")
	return request, body.Bytes()
}

func TestImageHandlerReplaceValid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		data   []byte
		active bool
	}{{"jpeg", []byte("jpeg bytes"), true}, {"png", []byte("png bytes"), false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := &handlerService{imageOut: product()}
			s.imageOut.Active = tc.active
			r, _ := multipartRequest(t, []multipartPart{{name: "file", filename: "../../client-name.any", data: tc.data}})
			w := httptest.NewRecorder()
			products.NewHandler(s).ReplaceImage(w, r)
			if w.Code != 200 || s.imageCalls != 1 || s.imageID != 7 || !bytes.Equal(s.imageData, tc.data) || !strings.Contains(w.Body.String(), `"product"`) {
				t.Fatal("PUT image valide incorrect")
			}
			if strings.Contains(w.Body.String(), "image_path") || strings.Contains(w.Body.String(), "storage_key") || strings.Contains(w.Body.String(), "/secret/") {
				t.Fatal("clé image exposée")
			}
		})
	}
}

func TestImageHandlerReplaceStrictMultipart(t *testing.T) {
	valid := multipartPart{name: "file", filename: "x.jpg", data: []byte("x")}
	tests := []struct {
		name    string
		parts   []multipartPart
		content string
		raw     string
	}{
		{"no_part", nil, "", ""},
		{"wrong_field", []multipartPart{{name: "photo", filename: "x.jpg", data: []byte("x")}}, "", ""},
		{"text_field", []multipartPart{{name: "file", data: []byte("x"), field: true}}, "", ""},
		{"two_files", []multipartPart{valid, valid}, "", ""},
		{"file_then_field", []multipartPart{valid, {name: "caption", data: []byte("x"), field: true}}, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &handlerService{}
			r, _ := multipartRequest(t, tc.parts)
			w := httptest.NewRecorder()
			products.NewHandler(s).ReplaceImage(w, r)
			if w.Code != 400 || s.imageCalls != 0 {
				t.Fatal("multipart non strict accepté")
			}
		})
	}
	for _, content := range []string{"application/json", "image/jpeg", "multipart/form-data", "multipart/form-data; boundary"} {
		s := &handlerService{}
		r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader("x"))
		r.SetPathValue("id", "7")
		r.Header.Set("Content-Type", content)
		w := httptest.NewRecorder()
		products.NewHandler(s).ReplaceImage(w, r)
		if w.Code != 415 || s.imageCalls != 0 {
			t.Fatalf("Content-Type %q accepté", content)
		}
	}
}

func TestImageHandlerReplaceTotalLimit(t *testing.T) {
	s := &handlerService{}
	r, _ := multipartRequest(t, []multipartPart{{name: "file", filename: "x.jpg", data: make([]byte, 5*1024*1024+64*1024)}})
	w := httptest.NewRecorder()
	products.NewHandler(s).ReplaceImage(w, r)
	if w.Code != http.StatusRequestEntityTooLarge || s.imageCalls != 0 {
		t.Fatalf("status=%d calls=%d", w.Code, s.imageCalls)
	}
}

func TestImageHandlerReplaceErrorsAndID(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"abc", nil, 400, 0}, {"0", nil, 400, 0}, {"-1", nil, 400, 0}, {"9223372036854775808", nil, 400, 0}, {"7", products.ValidationError{Field: "file", Reason: "empty"}, 400, 1}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{imageErr: tc.err}
		r, _ := multipartRequest(t, []multipartPart{{name: "file", filename: "x.jpg", data: nil}})
		r.SetPathValue("id", tc.id)
		w := httptest.NewRecorder()
		products.NewHandler(s).ReplaceImage(w, r)
		if w.Code != tc.status || s.imageCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("mapping PUT image incorrect")
		}
	}
}

func TestImageHandlerRemove(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"7", nil, 204, 1}, {"7", nil, 204, 1}, {"abc", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{removeImageErr: tc.err}
		r := httptest.NewRequest(http.MethodDelete, "/", strings.NewReader("ignored"))
		r.SetPathValue("id", tc.id)
		r.Header.Set("Content-Type", "text/plain")
		w := httptest.NewRecorder()
		products.NewHandler(s).RemoveImage(w, r)
		if w.Code != tc.status || s.removeImageCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") || (tc.status == 204 && (w.Body.Len() != 0 || w.Header().Get("Content-Type") != "")) {
			t.Fatal("DELETE image incorrect")
		}
	}
}
