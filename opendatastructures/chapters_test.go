package opendatastructures

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const fakeContents = `<HTML><BODY>
<A HREF="Acknowledgments.html">Acknowledgments</A>
<A HREF="1_Introduction.html">1. Introduction</A>
<A HREF="2_Array_Based_Lists.html">2. Array-Based Lists</A>
<A HREF="Index.html">Index</A>
</BODY></HTML>`

func TestChapters(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, fakeContents)
	}))
	defer ts.Close()

	c := NewClient()
	c.Rate = 0

	chapters, err := chaptersFromURL(context.Background(), c, ts.URL+"/ods-python/Contents.html", "python")
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 {
		t.Fatalf("want 2, got %d", len(chapters))
	}
	if chapters[0].Number != 1 {
		t.Errorf("Number[0] = %d, want 1", chapters[0].Number)
	}
	if chapters[0].Title != "Introduction" {
		t.Errorf("Title[0] = %q", chapters[0].Title)
	}
	if chapters[0].Lang != "python" {
		t.Errorf("Lang[0] = %q, want python", chapters[0].Lang)
	}
	if chapters[0].Rank != 1 {
		t.Errorf("Rank = %d, want 1", chapters[0].Rank)
	}
	if chapters[1].Number != 2 {
		t.Errorf("Number[1] = %d, want 2", chapters[1].Number)
	}
	if chapters[1].Title != "Array-Based Lists" {
		t.Errorf("Title[1] = %q", chapters[1].Title)
	}
}
