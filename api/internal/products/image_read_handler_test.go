package products_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/products"
)

func imageReadService(content []byte, contentType, etag string, closes *int) *handlerService {
	return &handlerService{imageReadOut: products.ProductImage{ContentType: contentType, Content: bytes.NewReader(content), Size: int64(len(content)), ETag: etag, Close: func() error { *closes++; return nil }}}
}

func TestImageHandlerGetCustomAndDefault(t *testing.T) {
	for _, tc := range []struct {
		name, contentType string
		content           []byte
	}{{"custom", "image/jpeg", []byte{0xff, 0xd8, 1, 2, 0xff, 0xd9}}, {"default", "image/png", []byte("png-default")}} {
		closes := 0
		s := imageReadService(tc.content, tc.contentType, `"opaque"`, &closes)
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("id", "7")
		w := httptest.NewRecorder()
		products.NewHandler(s).GetImage(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != tc.contentType || w.Header().Get("Cache-Control") != "private, no-cache" || w.Header().Get("ETag") != `"opaque"` || w.Header().Get("Last-Modified") != "" || !bytes.Equal(w.Body.Bytes(), tc.content) || closes != 1 {
			t.Fatalf("GET %s incorrect", tc.name)
		}
	}
}

func TestImageHandlerConditionalHeadAndRange(t *testing.T) {
	content := []byte("012345")
	closes := 0
	s := imageReadService(content, "image/png", `"etag-a"`, &closes)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue("id", "7")
	r.Header.Set("If-None-Match", `"other", "etag-a"`)
	w := httptest.NewRecorder()
	products.NewHandler(s).GetImage(w, r)
	if w.Code != 304 || w.Body.Len() != 0 || w.Header().Get("ETag") != `"etag-a"` || w.Header().Get("Cache-Control") != "private, no-cache" || closes != 1 {
		t.Fatal("304 incorrect")
	}
	closes = 0
	s = imageReadService(content, "image/png", `"etag-a"`, &closes)
	r = httptest.NewRequest(http.MethodHead, "/", nil)
	r.SetPathValue("id", "7")
	w = httptest.NewRecorder()
	products.NewHandler(s).GetImage(w, r)
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "6" || closes != 1 {
		t.Fatal("HEAD incorrect")
	}
	closes = 0
	s = imageReadService(content, "image/png", `"etag-a"`, &closes)
	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue("id", "7")
	r.Header.Set("Range", "bytes=1-2")
	w = httptest.NewRecorder()
	products.NewHandler(s).GetImage(w, r)
	if w.Code != 206 || w.Body.String() != "12" || w.Header().Get("Content-Range") != "bytes 1-2/6" || closes != 1 {
		t.Fatal("Range incorrect")
	}
}

func TestImageHandlerGetErrors(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"abc", nil, 400, 0}, {"0", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET_STORAGE_PATH"), 500, 1}} {
		s := &handlerService{imageReadErr: tc.err}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("id", tc.id)
		w := httptest.NewRecorder()
		products.NewHandler(s).GetImage(w, r)
		if w.Code != tc.status || s.imageReadCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET_STORAGE_PATH") {
			t.Fatal("erreur GET image incorrecte")
		}
	}
}
