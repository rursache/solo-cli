package client

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestListProcessingDocuments(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/processing-documents/list" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var req processingRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.StartIndex != 0 || req.MaxResults != 200 || req.SearchText != "orange" {
			t.Errorf("request = %+v", req)
		}
		w.Write([]byte(`{"Items":[
			{"DocumentUniqueCode":"findoc_up","OriginalFileName":"bon.jpg","DocumentSourceCode":"falcon-raw","EnteredOn":"2026-11-20T10:00:00+02:00","DaysWaiting":14,"EstimatedReadyOn":"2026-12-04T00:00:00+02:00","Tier":"Late","HasPreview":true,"PartyName":null,"Total":null,"CurrencyCode":null},
			{"DocumentUniqueCode":"findoc_spv","OriginalFileName":"","DocumentSourceCode":"spv","EnteredOn":"2026-12-01T10:00:00+02:00","DaysWaiting":3,"EstimatedReadyOn":"2026-12-15T00:00:00+02:00","Tier":"Ok","HasPreview":false,"PartyName":"Energie SA","Total":342.18,"CurrencyCode":"RON"}
		],"TotalResults":2}`))
	}))

	resp, err := c.ListProcessingDocuments(0, 200, "orange")
	if err != nil || len(resp.Items) != 2 || resp.TotalResults == nil || *resp.TotalResults != 2 {
		t.Fatalf("ListProcessingDocuments: %v, %+v", err, resp)
	}
	up, spv := resp.Items[0], resp.Items[1]
	if !up.IsOverdue() || up.IsEFactura() || up.Name() != "bon.jpg" || up.DaysWaiting != 14 {
		t.Errorf("upload = %+v", up)
	}
	if spv.IsOverdue() || !spv.IsEFactura() || spv.Name() != "findoc_spv" || *spv.PartyName != "Energie SA" || *spv.Total != 342.18 {
		t.Errorf("e-Factura = %+v", spv)
	}
}

func TestListRejectedDocuments(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/processing-documents/rejected" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if len(body) != 2 || body["StartIndex"] != 0.0 || body["MaxResults"] != 50.0 {
			t.Errorf("body = %v", body)
		}
		w.Write([]byte(`{"Items":[
			{"DocumentUniqueCode":"findoc_r1","OriginalFileName":"blurry.jpg","DocumentSourceCode":"falcon-raw","AllowResubmit":true,"UploadedOn":"2026-11-02T08:00:00+02:00","ReasonName":"Ilizibil","ReasonExplanation":"Poza este neclară"},
			{"DocumentUniqueCode":"findoc_r2","OriginalFileName":"dup.pdf","DocumentSourceCode":"spv","AllowResubmit":false,"ReasonName":null,"ReasonShortDescription":"Duplicat"},
			{"DocumentUniqueCode":"findoc_r3","OriginalFileName":"x.pdf","ReasonComment":"Lipsește CUI-ul"},
			{"DocumentUniqueCode":"findoc_r4","OriginalFileName":"y.pdf","ReasonExplanation":"  "}
		],"TotalResults":4}`))
	}))

	resp, err := c.ListRejectedDocuments(0, 50)
	if err != nil || len(resp.Items) != 4 {
		t.Fatalf("ListRejectedDocuments: %v, %+v", err, resp)
	}
	for i, want := range []string{
		"Ilizibil: Poza este neclară",
		"De verificat: Duplicat",
		"De verificat: Lipsește CUI-ul",
		"De verificat: " + defaultRejectedExplanation,
	} {
		if got := resp.Items[i].Reason(); got != want {
			t.Errorf("item %d reason = %q, want %q", i, got, want)
		}
	}
	if resp.Items[0].ActionText() != "upload again" || resp.Items[1].ActionText() != "not counted for taxes" || !resp.Items[1].IsEFactura() {
		t.Errorf("actions = %q %q", resp.Items[0].ActionText(), resp.Items[1].ActionText())
	}
}

func TestProcessingSummaries(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/processing-documents/summary":
			w.Write([]byte(`{"TotalDocuments":9,"BySource":[{"DocumentSourceCode":"falcon-raw","Count":7},{"DocumentSourceCode":"spv","Count":2}]}`))
		case "/api/processing-documents/rejected-summary":
			w.Write([]byte(`{"ToResolve":1,"JustSoYouKnow":2}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	s, err := c.GetProcessingSummary()
	if err != nil || s.TotalDocuments != 9 || s.Count(ProcessingSourceUpload) != 7 || s.Count(ProcessingSourceEFactura) != 2 || s.Count("other") != 0 {
		t.Errorf("summary = %+v, %v", s, err)
	}
	rs, err := c.GetRejectedSummary()
	if err != nil || rs.ToResolve != 1 || rs.JustSoYouKnow != 2 || rs.Total() != 3 {
		t.Errorf("rejected summary = %+v, %v", rs, err)
	}
}

func TestProcessingDocumentFileAndDownload(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/processing-documents/findoc_1/file":
			w.Write([]byte(`{"Ok":true,"ErrorMessage":null,"DownloadUrl":"https://s3.example.com/x","FileName":"bon.jpg","MimeType":"image/jpeg"}`))
		case r.URL.Path == "/api/processing-documents/findoc_bad/file":
			w.Write([]byte(`{"Ok":false,"ErrorMessage":"Document inexistent"}`))
		case r.URL.Path == "/api/processing-documents/findoc_1/download":
			if !strings.HasSuffix(r.Header.Get("Referer"), "/expenses") {
				t.Errorf("referer = %q", r.Header.Get("Referer"))
			}
			if r.URL.Query().Get("original") == "true" {
				w.Header().Set("Content-Type", "application/xml")
				w.Write([]byte(`<?xml version="1.0"?><Invoice/>`))
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	info, err := c.GetProcessingDocumentFile("findoc_1")
	if err != nil || info.FileName != "bon.jpg" || info.DownloadUrl == "" {
		t.Errorf("file = %+v, %v", info, err)
	}
	if _, err := c.GetProcessingDocumentFile("findoc_bad"); err == nil || !strings.Contains(err.Error(), "Document inexistent") {
		t.Errorf("Ok false must fail with the server message: %v", err)
	}
	f, err := c.DownloadProcessingDocument("findoc_1", false)
	if err != nil || f.Extension() != "jpg" {
		t.Errorf("download = %v, %v", f, err)
	}
	f, err = c.DownloadProcessingDocument("findoc_1", true)
	if err != nil || f.Extension() != "xml" {
		t.Errorf("original download = %v, %v", f, err)
	}
}

func TestDeleteProcessingDocument(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("method %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/processing-documents/findoc_ok":
			w.Write([]byte(`{"Ok":true}`))
		case "/api/processing-documents/findoc_no":
			w.Write([]byte(`{"Ok":false}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	if err := c.DeleteProcessingDocument("findoc_ok"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := c.DeleteProcessingDocument("findoc_no"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("Ok false must fail: %v", err)
	}
	if err := c.DeleteProcessingDocument(""); err == nil {
		t.Error("empty code must fail before any request")
	}
}
