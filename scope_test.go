package xmlctx_test

import (
	"encoding/xml"
	"maps"
	"testing"

	"github.com/invopop/xmlctx"
)

// scoped keeps the scope it was decoded with.
type scoped struct {
	Scope map[string]string
	Inner string
}

func (s *scoped) UnmarshalXMLScope(d *xml.Decoder, start xml.StartElement, scope map[string]string) error {
	var v struct {
		Inner string `xml:",innerxml"`
	}
	if err := d.DecodeElement(&v, &start); err != nil {
		return err
	}
	s.Scope = scope
	s.Inner = v.Inner
	return nil
}

type scopeList struct {
	Items []scoped `xml:"a:item"`
}

type scopeDoc struct {
	XMLName xml.Name  `xml:"doc"`
	List    scopeList `xml:"a:list"`
	Path    *scoped   `xml:"a:wrap>a:deep>a:path"`
	Single  *scoped   `xml:"a:single"`
	Other   *scoped   `xml:"b:other"`
}

func TestScopeUnmarshaler(t *testing.T) {
	data := `<doc xmlns="urn:root" xmlns:a="urn:a" xmlns:x="urn:x1">
  <a:list xmlns:y="urn:y">
    <a:item xmlns:x="urn:x2"><x:v/></a:item>
    <a:item><x:v/></a:item>
  </a:list>
  <a:wrap xmlns:w="urn:w"><a:deep xmlns:d="urn:d"><a:path/></a:deep></a:wrap>
  <a:single xmlns=""><v/></a:single>
  <b:other xmlns:b="urn:b"/>
</doc>`
	var doc scopeDoc
	err := xmlctx.Unmarshal([]byte(data), &doc, xmlctx.WithNamespaces(map[string]string{
		"":  "urn:root",
		"a": "urn:a",
		"b": "urn:b",
	}))
	if err != nil {
		t.Fatal(err)
	}

	want := []map[string]string{
		// a declaration on the element replaces the root's, and the list
		// element's declarations are in scope
		{"": "urn:root", "a": "urn:a", "x": "urn:x2", "y": "urn:y"},
		// the declarations of the previous sibling are not
		{"": "urn:root", "a": "urn:a", "x": "urn:x1", "y": "urn:y"},
	}
	if len(doc.List.Items) != len(want) {
		t.Fatalf("got %d items, want %d", len(doc.List.Items), len(want))
	}
	for i, w := range want {
		assertScope(t, doc.List.Items[i].Scope, w)
	}
	if doc.List.Items[0].Inner != "<x:v/>" {
		t.Errorf("inner = %q", doc.List.Items[0].Inner)
	}

	// the elements of a path field are in scope
	assertScope(t, doc.Path.Scope, map[string]string{"": "urn:root", "a": "urn:a", "x": "urn:x1", "d": "urn:d", "w": "urn:w"})

	// the declarations of earlier elements are gone after them
	assertScope(t, doc.Single.Scope, map[string]string{"": "", "a": "urn:a", "x": "urn:x1"})
	assertScope(t, doc.Other.Scope, map[string]string{"": "urn:root", "a": "urn:a", "b": "urn:b", "x": "urn:x1"})
}

// both implements ScopeUnmarshaler and xml.Unmarshaler, and records which
// one the decoder called.
type both struct {
	Called string
}

func (b *both) UnmarshalXMLScope(d *xml.Decoder, _ xml.StartElement, _ map[string]string) error {
	b.Called = "UnmarshalXMLScope"
	return d.Skip()
}

func (b *both) UnmarshalXML(d *xml.Decoder, _ xml.StartElement) error {
	b.Called = "UnmarshalXML"
	return d.Skip()
}

func TestScopeUnmarshalerBeforeUnmarshaler(t *testing.T) {
	var doc struct {
		Item both `xml:"item"`
	}
	if err := xmlctx.Unmarshal([]byte(`<doc><item/></doc>`), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Item.Called != "UnmarshalXMLScope" {
		t.Errorf("called %s, want UnmarshalXMLScope", doc.Item.Called)
	}
}

func assertScope(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("scope = %v, want %v", got, want)
	}
}

type scribbler struct{}

func (scribbler) UnmarshalXMLScope(d *xml.Decoder, start xml.StartElement, scope map[string]string) error {
	scope["a"] = "urn:changed"
	scope["new"] = "urn:new"
	return d.Skip()
}

func TestScopeUnmarshalerOwnsItsScope(t *testing.T) {
	type doc struct {
		XMLName xml.Name   `xml:"doc"`
		First   *scribbler `xml:"a:first"`
		Second  *scoped    `xml:"a:second"`
		Third   *scoped    `xml:"plain"`
	}
	data := `<doc xmlns:a="urn:a"><a:first/><a:second/></doc>`
	var d doc
	if err := xmlctx.Unmarshal([]byte(data), &d, xmlctx.WithNamespaces(map[string]string{"a": "urn:a"})); err != nil {
		t.Fatal(err)
	}
	assertScope(t, d.Second.Scope, map[string]string{"a": "urn:a"})

	var e doc
	if err := xmlctx.Unmarshal([]byte(`<doc><plain/></doc>`), &e); err != nil {
		t.Fatal(err)
	}
	if e.Third.Scope == nil || len(e.Third.Scope) != 0 {
		t.Errorf("scope = %#v, want an empty map", e.Third.Scope)
	}
}
