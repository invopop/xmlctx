package xmlctx_test

import (
	"encoding/xml"
	"testing"

	"github.com/invopop/xmlctx"
)

// invoice declares no namespaces: Marshal writes them from the map.
type invoice struct {
	XMLName xml.Name `xml:"Invoice"`
	ID      string   `xml:"cbc:ID"`
	Party   *party   `xml:"cac:Party"`
}

type party struct {
	Name string `xml:"cbc:Name"`
}

var invoiceNS = map[string]string{
	"":    "urn:invoice",
	"cbc": "urn:cbc",
	"cac": "urn:cac",
}

// legacy keeps declarations in fields, as decoded documents do. Its cbc
// declaration is written even when empty, as an empty field is.
type legacy struct {
	XMLName xml.Name
	NS      string `xml:"xmlns,attr,omitempty"`
	CBC     string `xml:"xmlns:cbc,attr"`
	QDT     string `xml:"xmlns:qdt,attr,omitempty"`
	ID      string `xml:"id,attr,omitempty"`
	Value   string `xml:"cbc:Value"`
	Nested  *nested
}

type nested struct {
	XMLName xml.Name `xml:"ext:Nested"`
	EXT     string   `xml:"xmlns:ext,attr"`
	Note    string   `xml:"ext:Note"`
}

func TestMarshal(t *testing.T) {
	tests := []struct {
		name string
		v    any
		ns   map[string]string
		want string
	}{
		{
			name: "declares the map on the root, default first, then prefixes in order",
			v:    invoice{ID: "INV-1", Party: &party{Name: "Seller"}},
			ns:   invoiceNS,
			want: `<Invoice xmlns="urn:invoice" xmlns:cac="urn:cac" xmlns:cbc="urn:cbc">` +
				`<cbc:ID>INV-1</cbc:ID><cac:Party><cbc:Name>Seller</cbc:Name></cac:Party></Invoice>`,
		},
		{
			name: "replaces the root declarations the map covers and keeps the others",
			v: legacy{
				XMLName: xml.Name{Space: "urn:invoice", Local: "Invoice"},
				NS:      "urn:invoice",
				CBC:     "",
				QDT:     "urn:qdt",
				ID:      "a",
				Value:   "x",
			},
			ns: map[string]string{"": "urn:invoice", "cbc": "urn:cbc"},
			want: `<Invoice xmlns="urn:invoice" xmlns:cbc="urn:cbc" xmlns:qdt="urn:qdt" id="a">` +
				`<cbc:Value>x</cbc:Value></Invoice>`,
		},
		{
			name: "a declaration the map covers with another URI is replaced",
			v:    legacy{XMLName: xml.Name{Local: "Invoice"}, CBC: "urn:other", Value: "x"},
			ns:   map[string]string{"cbc": "urn:cbc"},
			want: `<Invoice xmlns:cbc="urn:cbc"><cbc:Value>x</cbc:Value></Invoice>`,
		},
		{
			name: "leaves declarations below the root as they are",
			v: legacy{
				XMLName: xml.Name{Local: "Invoice"},
				Nested:  &nested{EXT: "urn:ext", Note: "n"},
			},
			ns: map[string]string{"cbc": "urn:cbc", "ext": "urn:root-ext"},
			want: `<Invoice xmlns:cbc="urn:cbc" xmlns:ext="urn:root-ext">` +
				`<cbc:Value></cbc:Value><ext:Nested xmlns:ext="urn:ext"><ext:Note>n</ext:Note></ext:Nested></Invoice>`,
		},
		{
			name: "writes a prefixed root name as it is",
			v: struct {
				XMLName xml.Name `xml:"p:Doc"`
				ID      string   `xml:"p:ID"`
			}{ID: "1"},
			ns:   map[string]string{"p": "urn:p"},
			want: `<p:Doc xmlns:p="urn:p"><p:ID>1</p:ID></p:Doc>`,
		},
		{
			name: "keeps the escaping of other root attributes",
			v: struct {
				XMLName xml.Name `xml:"Doc"`
				Note    string   `xml:"note,attr"`
			}{Note: `a "b" & <c> 'd'`},
			ns:   map[string]string{"": "urn:doc"},
			want: `<Doc xmlns="urn:doc" note="a &#34;b&#34; &amp; &lt;c&gt; &#39;d&#39;"></Doc>`,
		},
		{
			name: "without namespaces it writes what encoding/xml writes",
			v:    invoice{ID: "INV-1"},
			ns:   nil,
			want: `<Invoice><cbc:ID>INV-1</cbc:ID></Invoice>`,
		},
		{
			name: "a value that writes nothing stays empty",
			v:    (*invoice)(nil),
			ns:   invoiceNS,
			want: ``,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := xmlctx.Marshal(tt.v, xmlctx.WithNamespaces(tt.ns))
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("Marshal:\n got: %s\nwant: %s", got, tt.want)
			}
		})
	}
}

func TestMarshalIndent(t *testing.T) {
	got, err := xmlctx.MarshalIndent(invoice{ID: "INV-1"}, "", "  ", xmlctx.WithNamespaces(invoiceNS))
	if err != nil {
		t.Fatalf("MarshalIndent: %v", err)
	}
	want := `<Invoice xmlns="urn:invoice" xmlns:cac="urn:cac" xmlns:cbc="urn:cbc">
  <cbc:ID>INV-1</cbc:ID>
</Invoice>`
	if string(got) != want {
		t.Errorf("MarshalIndent:\n got: %s\nwant: %s", got, want)
	}

	// A prefix puts text before the root, which must not be mistaken for it.
	got, err = xmlctx.MarshalIndent(invoice{ID: "INV-1"}, "> ", "  ", xmlctx.WithNamespaces(invoiceNS))
	if err != nil {
		t.Fatalf("MarshalIndent with prefix: %v", err)
	}
	want = `> <Invoice xmlns="urn:invoice" xmlns:cac="urn:cac" xmlns:cbc="urn:cbc">
>   <cbc:ID>INV-1</cbc:ID>
> </Invoice>`
	if string(got) != want {
		t.Errorf("MarshalIndent with prefix:\n got: %s\nwant: %s", got, want)
	}
}

func TestMarshalReturnsEncodingErrors(t *testing.T) {
	_, err := xmlctx.Marshal(make(chan int), xmlctx.WithNamespaces(invoiceNS))
	if err == nil {
		t.Fatal("Marshal: want the encoding/xml error for an unsupported type, got nil")
	}
}

// A document that uses its own prefixes decodes and encodes again with the
// same map, and the output decodes to the same values.
func TestMarshalRoundTrip(t *testing.T) {
	src := `<inv:Invoice xmlns:inv="urn:invoice" xmlns:b="urn:cbc">` +
		`<b:ID>INV-1</b:ID><a:Party xmlns:a="urn:cac"><b:Name>Seller</b:Name></a:Party></inv:Invoice>`
	var first invoice
	if err := xmlctx.Unmarshal([]byte(src), &first, xmlctx.WithNamespaces(invoiceNS)); err != nil {
		t.Fatalf("Unmarshal source: %v", err)
	}
	out, err := xmlctx.Marshal(first, xmlctx.WithNamespaces(invoiceNS))
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var second invoice
	if err := xmlctx.Unmarshal(out, &second, xmlctx.WithNamespaces(invoiceNS)); err != nil {
		t.Fatalf("Unmarshal output: %v", err)
	}
	if second.ID != "INV-1" || second.Party == nil || second.Party.Name != "Seller" {
		t.Errorf("output decodes to %+v, want ID INV-1 and party Seller; output: %s", second, out)
	}
}
