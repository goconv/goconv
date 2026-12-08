package goconv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPClientServerEnvelope(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/formats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":0,"message":"ok","data":{"formats":[{"source":"docx","category":"writer","targets":["md"]}]}}`)
	})
	mux.HandleFunc("/v1/convert", func(w http.ResponseWriter, r *http.Request) {
		switch r.FormValue("target_format") {
		case "md":
			fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"format":"md","url":%q}}`, "http://"+r.Host+"/v1/outputs/job/result.md")
		case "missing-data":
			fmt.Fprint(w, `{"code":0,"message":"ok","data":null}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"code":1001,"message":"invalid target","data":{"stderr":"filter unavailable"}}`)
		}
	})
	mux.HandleFunc("/v1/pdf/pages", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"assets":[{"name":"page-1.png","url":%q}]}}`, "http://"+r.Host+"/v1/outputs/job/page-1.png")
	})
	mux.HandleFunc("/v1/outputs/job/result.md", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "# Preserved content")
	})
	mux.HandleFunc("/v1/outputs/job/page-1.png", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":1004,"message":"output expired","data":{}}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := New(server.URL)
	ctx := context.Background()

	t.Run("formats", func(t *testing.T) {
		result, err := client.Formats(ctx)
		if err != nil || result == nil || len(result.Formats) != 1 || result.Formats[0].Source != "docx" {
			t.Fatalf("Formats = %+v, %v", result, err)
		}
	})
	t.Run("convert and download", func(t *testing.T) {
		result, err := client.Convert(ctx, ConvertRequest{FileName: "test.docx", TargetFormat: "md"})
		if err != nil {
			t.Fatal(err)
		}
		content, err := client.DownloadResult(ctx, result)
		if err != nil || string(content) != "# Preserved content" {
			t.Fatalf("DownloadResult = %q, %v", content, err)
		}
	})
	t.Run("asset and download error", func(t *testing.T) {
		assets, err := client.PDFPages(ctx, PDFPagesRequest{})
		if err != nil || len(assets) != 1 {
			t.Fatalf("PDFPages = %+v, %v", assets, err)
		}
		_, err = client.DownloadAsset(ctx, assets[0])
		var apiError *ErrorResponse
		if !errors.As(err, &apiError) || apiError.Code != "1004" || apiError.Message != "output expired" {
			t.Fatalf("DownloadAsset error = %v", err)
		}
	})
	t.Run("conversion error", func(t *testing.T) {
		_, err := client.Convert(ctx, ConvertRequest{FileName: "test.docx", TargetFormat: "invalid"})
		var apiError *ErrorResponse
		if !errors.As(err, &apiError) || apiError.Code != "1001" || apiError.Message != "invalid target" || apiError.Stderr != "filter unavailable" {
			t.Fatalf("Convert error = %v", err)
		}
	})
	t.Run("missing result", func(t *testing.T) {
		if _, err := client.Convert(ctx, ConvertRequest{FileName: "test.docx", TargetFormat: "missing-data"}); err == nil {
			t.Fatal("Convert accepted a response without result data")
		}
	})
}
