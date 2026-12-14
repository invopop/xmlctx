package main

import (
	"encoding/xml"
	"fmt"
	"log"

	"github.com/invopop/xmlctx"
)

// namespaces maps the prefixes of the struct tags to their URIs. The same
// map decodes and encodes, so the struct has no fields for declarations.
var namespaces = map[string]string{
	"":     "http://example.com/user",
	"addr": "http://example.com/address",
}

// Person uses the addr prefix in its tags.
type Person struct {
	XMLName xml.Name `xml:"person"`
	Name    string   `xml:"name"`
	Email   string   `xml:"email"`
	City    string   `xml:"addr:city"`
	Country string   `xml:"addr:country"`
}

func main() {
	// A document that uses its own prefix, a, for the address namespace.
	src := `<person xmlns="http://example.com/user" xmlns:a="http://example.com/address">
  <name>Jane Smith</name>
  <email>jane@example.com</email>
  <a:city>San Francisco</a:city>
  <a:country>USA</a:country>
</person>`

	var person Person
	if err := xmlctx.Unmarshal([]byte(src), &person, xmlctx.WithNamespaces(namespaces)); err != nil {
		log.Fatal(err)
	}

	out, err := xmlctx.MarshalIndent(person, "", "  ", xmlctx.WithNamespaces(namespaces))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(xml.Header + string(out))

	var decoded Person
	if err := xmlctx.Unmarshal(out, &decoded, xmlctx.WithNamespaces(namespaces)); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\nDecoded again: %s, %s\n", decoded.Name, decoded.City)
}
