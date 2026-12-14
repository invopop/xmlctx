package xmlctx

import (
	"bytes"
	"encoding/xml"
	"io"
	"sort"
)

// Marshal returns the XML encoding of v, as xml.Marshal does, with the
// namespaces given by WithNamespaces declared on the root element: the same
// map that decodes the document encodes it. v must encode to one element.
//
// The map's declarations come first on the root, the default namespace and
// then the prefixes in byte order, as canonical XML orders them. The
// map decides: a declaration that v writes on the root for a prefix the map
// covers is dropped, whether it comes from a field holding a decoded
// declaration or from the root's XMLName.Space. Other attributes, and all
// elements below the root, are written as encoding/xml writes them, so an
// XMLName.Space that decoding set below the root is still declared there.
//
// The prefixes and namespaces are written as given: as with struct tags,
// they must be valid XML names and non-empty namespaces. To find the root,
// the output is read back with encoding/xml up to the root start tag, so
// output it can't read there, such as an element name that isn't an XML
// name, is an error. Only WithNamespaces applies to encoding; the other
// options are ignored.
func Marshal(v any, opts ...Option) ([]byte, error) {
	data, err := xml.Marshal(v)
	if err != nil {
		return nil, err
	}
	return declareNamespaces(data, encodeNamespaces(opts))
}

// MarshalIndent works like Marshal, indenting as xml.MarshalIndent does.
func MarshalIndent(v any, prefix, indent string, opts ...Option) ([]byte, error) {
	data, err := xml.MarshalIndent(v, prefix, indent)
	if err != nil {
		return nil, err
	}
	return declareNamespaces(data, encodeNamespaces(opts))
}

// encodeNamespaces returns the namespaces the options set.
func encodeNamespaces(opts []Option) map[string]string {
	d := new(Decoder)
	for _, opt := range opts {
		opt(d)
	}
	return d.namespaces
}

// declareNamespaces rewrites the first start element of data with the
// declarations of ns. The rest of data is kept byte for byte.
func declareNamespaces(data []byte, ns map[string]string) ([]byte, error) {
	if len(ns) == 0 {
		return data, nil
	}
	prefixes := make([]string, 0, len(ns))
	for p := range ns {
		prefixes = append(prefixes, p)
	}
	sort.Strings(prefixes) // "" sorts first: the default namespace leads

	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		from := d.InputOffset()
		tok, err := d.RawToken()
		if err == io.EOF {
			return data, nil // no element to declare them on
		}
		if err != nil {
			return nil, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		to := d.InputOffset()

		var b bytes.Buffer
		b.Write(data[:from])
		b.WriteByte('<')
		b.WriteString(qualified(start.Name))
		for _, p := range prefixes {
			name := "xmlns"
			if p != "" {
				name += ":" + p
			}
			writeAttr(&b, name, ns[p])
		}
		for _, a := range start.Attr {
			if p, ok := declared(a); ok {
				if _, covered := ns[p]; covered {
					continue
				}
			}
			writeAttr(&b, qualified(a.Name), a.Value)
		}
		b.WriteByte('>') // encoding/xml never writes an empty-element tag
		b.Write(data[to:])
		return b.Bytes(), nil
	}
}

// declared reports the prefix an attribute declares, "" for the default
// namespace, when it is a namespace declaration. Names are raw, as
// RawToken returns them: the prefix is in Space.
func declared(a xml.Attr) (string, bool) {
	switch {
	case a.Name.Space == "xmlns":
		return a.Name.Local, true
	case a.Name.Space == "" && a.Name.Local == "xmlns":
		return "", true
	}
	return "", false
}

func qualified(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

func writeAttr(b *bytes.Buffer, name, value string) {
	b.WriteByte(' ')
	b.WriteString(name)
	b.WriteString(`="`)
	_ = xml.EscapeText(b, []byte(value)) // a bytes.Buffer does not fail
	b.WriteByte('"')
}
