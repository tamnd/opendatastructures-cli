package opendatastructures

// Chapter is one numbered chapter in the Open Data Structures book.
type Chapter struct {
	Rank   int    `json:"rank"   csv:"rank"   tsv:"rank"`
	Number int    `json:"number" csv:"number" tsv:"number"`
	Title  string `json:"title"  csv:"title"  tsv:"title"`
	Lang   string `json:"lang"   csv:"lang"   tsv:"lang"`
	URL    string `json:"url"    csv:"url"    tsv:"url"`
}
