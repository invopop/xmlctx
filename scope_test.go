package xmlctx_test

import (
	"encoding/xml"
	"fmt"
	"maps"
	"strings"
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

// both implements both interfaces and records which one was called.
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

// skipper implements ScopeUnmarshaler and ignores its scope.
type skipper struct{}

func (*skipper) UnmarshalXMLScope(d *xml.Decoder, _ xml.StartElement, _ map[string]string) error {
	return d.Skip()
}

var allocsNS = xmlctx.WithNamespaces(map[string]string{"a": "urn:a"})

// decodeAllocs reports the allocations that decoding data into newV() takes.
func decodeAllocs(t *testing.T, data string, newV func() any) float64 {
	t.Helper()
	return testing.AllocsPerRun(10, func() {
		if err := xmlctx.Unmarshal([]byte(data), newV(), allocsNS); err != nil {
			t.Fatal(err)
		}
	})
}

// parseAllocs reports the allocations that encoding/xml takes to read data.
func parseAllocs(data string) float64 {
	return testing.AllocsPerRun(10, func() {
		d := xml.NewDecoder(strings.NewReader(data))
		for {
			if _, err := d.Token(); err != nil {
				return
			}
		}
	})
}

// TestScopeCopiedOnlyWhereRead checks that only a struct copies the scope for a declaration.
func TestScopeCopiedOnlyWhereRead(t *testing.T) {
	doc := func(elem string) string {
		return `<doc xmlns:a="urn:a">` + strings.Repeat(elem, 20) + `</doc>`
	}
	decoded := func(plain, declared string, newV func() any) float64 {
		return decodeAllocs(t, doc(declared), newV) - decodeAllocs(t, doc(plain), newV)
	}
	parsed := func(plain, declared string) float64 {
		return parseAllocs(doc(declared)) - parseAllocs(doc(plain))
	}

	t.Run("string", func(t *testing.T) {
		plain, declared := `<a:v>x</a:v>`, `<a:v xmlns:a="urn:a">x</a:v>`
		got := decoded(plain, declared, func() any {
			return new(struct {
				V []string `xml:"a:v"`
			})
		})
		if want := parsed(plain, declared); got > want {
			t.Errorf("declarations took %v more allocations, want at most %v for parsing them", got, want)
		}
	})

	t.Run("ScopeUnmarshaler", func(t *testing.T) {
		plain, declared := `<a:s/>`, `<a:s xmlns:a="urn:a"/>`
		got := decoded(plain, declared, func() any {
			return new(struct {
				S []skipper `xml:"a:s"`
			})
		})
		if want := parsed(plain, declared); got > want {
			t.Errorf("declarations took %v more allocations, want at most %v for parsing them", got, want)
		}
	})

	t.Run("pointer to struct", func(t *testing.T) {
		type item struct {
			V string `xml:"a:v"`
		}
		plain, declared := `<a:item><a:v>x</a:v></a:item>`, `<a:item xmlns:a="urn:a"><a:v>x</a:v></a:item>`
		pointers := decoded(plain, declared, func() any {
			return new(struct {
				Items []*item `xml:"a:item"`
			})
		})
		values := decoded(plain, declared, func() any {
			return new(struct {
				Items []item `xml:"a:item"`
			})
		})
		if pointers != values {
			t.Errorf("declarations took %v more allocations behind a pointer, %v without", pointers, values)
		}
	})
}

// TestScopeSizedToFit checks that 8 prefixes in scope cost no more than 7 (one map group),
// also when the element redeclares one of them.
func TestScopeSizedToFit(t *testing.T) {
	newV := func() any {
		return new(struct {
			S []skipper `xml:"a:s"`
		})
	}
	for name, elem := range map[string]string{"declares nothing": `<a:s/>`, "redeclares a": `<a:s xmlns:a="urn:a"/>`} {
		t.Run(name, func(t *testing.T) {
			doc := func(prefixes int) string {
				var b strings.Builder
				b.WriteString(`<doc xmlns:a="urn:a"`)
				for i := 1; i < prefixes; i++ {
					fmt.Fprintf(&b, ` xmlns:p%d="urn:p"`, i)
				}
				fmt.Fprintf(&b, `>%s</doc>`, strings.Repeat(elem, 20))
				return b.String()
			}
			got := decodeAllocs(t, doc(8), newV) - decodeAllocs(t, doc(7), newV)
			if want := parseAllocs(doc(8)) - parseAllocs(doc(7)); got > want {
				t.Errorf("8 prefixes took %v more allocations than 7, want at most %v for parsing the extra one", got, want)
			}
		})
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
