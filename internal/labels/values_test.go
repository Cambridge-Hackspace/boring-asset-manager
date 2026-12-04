package labels

import (
	"errors"
	"testing"
)

// {{value.<key>}} is filled from what a label is printed from in place of
// an asset (docs/labels.md#values).
func TestValueBindings(t *testing.T) {
	b, err := ParseBinding("Hello, {{ value.name }} ({{value.host}})")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Resolve(Data{Values: map[string]string{"name": "Ada", "host": "Grace"}}); got != "Hello, Ada (Grace)" {
		t.Errorf("resolved %q", got)
	}
	// A value not given resolves empty, as a field does; printing refuses
	// that before it is laid out.
	if got := b.Resolve(Data{}); got != "Hello,  ()" {
		t.Errorf("resolved with no values: %q", got)
	}
	for _, bad := range []string{"{{value.}}", "{{value.Name}}", "{{value.a-b}}", "{{values.name}}"} {
		if _, err := ParseBinding(bad); !errors.Is(err, ErrInvalidBinding) {
			t.Errorf("%s parsed: %v", bad, err)
		}
	}
}

// Every placeholder written back as String parses to itself, so a message
// naming one names the one the template has.
func TestRefStringRoundTrips(t *testing.T) {
	names := []string{"asset.code.qr", "field.serial", "value.name"}
	for name := range simpleRefs {
		names = append(names, name)
	}
	for _, name := range names {
		ref, err := parseRef(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := ref.String(); got != "{{"+name+"}}" {
			t.Errorf("%s: String is %s", name, got)
		}
	}
}

func TestValueKeysAndAssetPart(t *testing.T) {
	parse := func(elements string) *Template {
		t.Helper()
		tpl, err := Parse([]byte(`{"id":"t","name":"T","units":"mm","width":60,"height":30,"dpi":300,"layering":"list","elements":[` + elements + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		return tpl
	}
	const name = `{"type":"text","x":1,"y":1,"width":40,"height":8,"font_size":10,"content_binding":"{{value.name}} at {{base_url}}"}`
	const pass = `{"type":"generator","generator_type":"qr","x":42,"y":1,"width":15,"height":15,"content_binding":"{{value.pass}}"}`
	const again = `{"type":"text","x":1,"y":10,"width":40,"height":8,"font_size":10,"content_binding":"{{value.name}}"}`

	values := parse(name + "," + pass + "," + again)
	if got := values.ValueKeys(); len(got) != 2 || got[0] != "name" || got[1] != "pass" {
		t.Errorf("value keys %v, want [name pass] once each, in order", got)
	}
	if part := values.AssetPart(); part != "" {
		t.Errorf("a template of values and {{base_url}} needs %q of an asset", part)
	}

	// An alternative's values count too.
	withAlt := parse(`{"type":"text","x":1,"y":1,"width":40,"height":8,"font_size":10,"min_size":5,"when_too_small":"alternative","content_binding":"x",
	  "alternative":{"type":"text","x":0,"y":0,"width":0,"height":0,"font_size":6,"content_binding":"{{value.short}}"}}`)
	if got := withAlt.ValueKeys(); len(got) != 1 || got[0] != "short" {
		t.Errorf("alternative's value keys %v", got)
	}

	for want, element := range map[string]string{
		"{{asset.name}}":          `{"type":"text","x":1,"y":20,"width":40,"height":8,"font_size":10,"content_binding":"{{asset.name}}"}`,
		"{{field.serial}}":        `{"type":"text","x":1,"y":20,"width":40,"height":8,"font_size":10,"content_binding":"S/N {{field.serial}}"}`,
		"{{asset.code.micro_qr}}": `{"type":"generator","generator_type":"micro_qr","x":42,"y":16,"width":12,"height":12}`,
		IconOfAsset:               `{"type":"icon","x":1,"y":20,"width":8,"height":8,"icon":"{{asset.icon}}"}`,
	} {
		if got := parse(name + "," + element).AssetPart(); got != want {
			t.Errorf("with %s: AssetPart %q, want %q", element, got, want)
		}
	}
}
