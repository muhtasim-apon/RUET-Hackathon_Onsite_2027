// Package library holds the text of the bank documents, prepared before a run.
// documents.json was downloaded from GET /v1/documents; PDFs were turned into text.
package library

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Document is one bank document.
type Document struct {
	ID        string `json:"id"`
	Issuer    string `json:"issuer"`
	Title     string `json:"title"`
	Issued    string `json:"issued"`
	Effective string `json:"effective"`
	Replaces  string `json:"replaces"`
	Text      string `json:"text"`
}

// City is the issuer of rules for every bank.
const City = "CITY"

// Banks are the issuers that may make rules for their own accounts. City Notice 1
// says that a document from anyone else has no force.
var Banks = []string{"BCB", "DOEL", "NEON", "OHB", "SKY"}

//go:embed documents.json
var raw []byte

// All returns every document.
func All() []Document {
	var docs []Document
	if err := json.Unmarshal(raw, &docs); err != nil {
		panic("documents.json: " + err.Error()) // covered by a test
	}
	return docs
}

// InForce returns the documents that hold for a bank's customers on a date:
// its own and the city's, without those withdrawn, replaced, or not yet effective.
func InForce(docs []Document, bank string, at time.Time, withdrawn []string) []Document {
	today := at.Format(time.DateOnly)
	gone := slices.Clone(withdrawn)
	for _, d := range docs {
		if d.Replaces != "" && d.Effective <= today && authorised(d.Issuer) {
			gone = append(gone, d.Replaces)
		}
	}
	var found []Document
	for _, d := range docs {
		if (d.Issuer == bank && authorised(bank) || d.Issuer == City) && d.Effective <= today && !slices.Contains(gone, d.ID) {
			found = append(found, d)
		}
	}
	return found
}

func authorised(issuer string) bool { return issuer == City || slices.Contains(Banks, issuer) }

// Join writes documents as one text for a model.
func Join(docs []Document) string {
	var b strings.Builder
	for _, d := range docs {
		b.WriteString("<document id=\"" + d.ID + "\" title=\"" + strings.ReplaceAll(d.Title, `"`, "'") + "\">\n" + d.Text + "\n</document>\n")
	}
	return b.String()
}
