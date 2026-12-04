package live

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/labels"
)

const tag = `{"units":"mm","width":20,"height":10,"dpi":300,"layering":"list","elements":[
  {"type":"text","x":1,"y":1,"width":18,"height":8,"font_size":10,"content_binding":"{{field.room}}"}]}`

const sample = `{"asset_id":"00000000-0000-4000-8000-000000000000","asset_name":"Sample asset","codes":{"qr":"BAM-0001"},"fields":{}}`

// TestRenderPlaceholders fills the fields a template binds, as the server's
// preview of no asset does, only when asked to.
func TestRenderPlaceholders(t *testing.T) {
	r := New()
	res := r.Render([]byte(tag), []byte(sample), true)
	if len(res.Problems) != 0 || res.Width != 236 || res.Height != 118 || len(res.Pixels) != 236*118*4 {
		t.Fatalf("got %dx%d, %d bytes, %v", res.Width, res.Height, len(res.Pixels), res.Problems)
	}
	if v := res.Description.Elements[0].Value; v != "[room]" {
		t.Errorf("placeholder: got %q", v)
	}
	black := 0
	for i := 0; i < len(res.Pixels); i += 4 {
		if res.Pixels[i] == 0 {
			black++
		}
		if res.Pixels[i+3] != 0xff || res.Pixels[i] != res.Pixels[i+1] || res.Pixels[i] != res.Pixels[i+2] {
			t.Fatalf("dot %d is not opaque gray: %v", i/4, res.Pixels[i:i+4])
		}
	}
	if black == 0 {
		t.Error("the text drew no dots")
	}
	if res := r.Render([]byte(tag), []byte(sample), false); res.Description.Elements[0].Value != "" {
		t.Errorf("without placeholders: got %q", res.Description.Elements[0].Value)
	}
}

// TestRenderProblems answers as the server's preview does when a template
// cannot be drawn.
// A template printed from values (docs/labels.md#values) shows each value
// as its key in brackets: no asset has values, so with an asset's data too.
func TestRenderValuePlaceholders(t *testing.T) {
	r := New()
	badge := strings.Replace(tag, `{{field.room}}`, `{{value.name}}`, 1)
	if badge == tag {
		t.Fatal("the tag template no longer binds {{field.room}}")
	}
	for _, placeholders := range []bool{true, false} {
		res := r.Render([]byte(badge), []byte(sample), placeholders)
		if len(res.Problems) != 0 || res.Description.Elements[0].Value != "[name]" {
			t.Errorf("placeholders %v: got %+v, %v", placeholders, res.Description.Elements, res.Problems)
		}
	}
}

func TestRenderProblems(t *testing.T) {
	r := New()
	for name, c := range map[string]struct{ template, data, path, message string }{
		"not an object": {`[1]`, sample, "", "template must be a JSON object"},
		"invalid":       {strings.Replace(tag, `"dpi":300`, `"dpi":5`, 1), sample, "dpi", ""},
		"bad data":      {tag, `[`, "", "data must be"},
		"missing image": {strings.Replace(tag, `"elements":[`, `"elements":[{"type":"static_image","x":0,"y":0,"width":5,"height":5,"image_id":"7c9e6679-7425-40de-944b-e07fc1f90ae7"},`, 1), sample, "elements[0]", "missing"},
	} {
		res := r.Render([]byte(c.template), []byte(c.data), true)
		if len(res.Problems) == 0 || res.Pixels != nil || res.Problems[0].Path != c.path || !strings.Contains(res.Problems[0].Message, c.message) {
			t.Errorf("%s: got %+v", name, res.Problems)
		}
	}
	if err := r.AddImage("x", []byte("not an image")); err == nil || r.HasImage("x") {
		t.Error("an undecodable image was added")
	}
}

// TestRenderDrawsTheDesign checks a template that prints mirrored and
// turned is drawn as designed, the right way round and level, as it is
// edited.
func TestRenderDrawsTheDesign(t *testing.T) {
	r := New()
	designed := r.Render([]byte(tag), []byte(sample), true)
	printed := r.Render([]byte(strings.Replace(tag, `"dpi":300`, `"dpi":300,"print_mirror":"across","print_rotation":30`, 1)), []byte(sample), true)
	if len(printed.Problems) != 0 || !bytes.Equal(printed.Pixels, designed.Pixels) {
		t.Errorf("drawn otherwise than designed: %v", printed.Problems)
	}
}

// TestParityFixture draws every case of the fixture the WebAssembly build is
// checked against, natively: the hashes are the server's own.
func TestParityFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "render", "testdata", "live_parity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string            `json:"name"`
		Template json.RawMessage   `json:"template"`
		Data     json.RawMessage   `json:"data"`
		Images   map[string]string `json:"images"`
		Icons    json.RawMessage   `json:"icons"`
		Palette  labels.Palette    `json:"palette"`
		Width    int               `json:"width"`
		Height   int               `json:"height"`
		SHA256   string            `json:"sha256"`
		Colors   bool              `json:"colors"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 9 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		r := New()
		for id, b64 := range c.Images {
			data, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.AddImage(id, data); err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
		}
		if len(c.Icons) > 0 {
			if err := r.SetIcons(c.Icons); err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
		}
		res := r.RenderIn(c.Palette, c.Template, c.Data, false)
		if len(res.Problems) > 0 {
			t.Errorf("%s: %+v", c.Name, res.Problems)
			continue
		}
		h := sha256.New()
		for i := 0; i < len(res.Pixels); i += 4 {
			if c.Colors {
				h.Write(res.Pixels[i : i+3])
			} else {
				h.Write(res.Pixels[i : i+1])
			}
		}
		if res.Width != c.Width || res.Height != c.Height || hex.EncodeToString(h.Sum(nil)) != c.SHA256 {
			t.Errorf("%s: drawn differently from the server", c.Name)
		}
	}
}

// TestRenderHidden leaves elements hidden out of the dots, but still says
// how they were laid out, as the editor needs of text being typed.
func TestRenderHidden(t *testing.T) {
	r := New()
	all := r.Render([]byte(tag), []byte(sample), true)
	hidden := r.Render([]byte(tag), []byte(sample), true, 0)
	black := func(res Result) int {
		n := 0
		for i := 0; i < len(res.Pixels); i += 4 {
			if res.Pixels[i] == 0 {
				n++
			}
		}
		return n
	}
	if black(all) == 0 || black(hidden) != 0 {
		t.Errorf("black dots: %d drawn, %d hidden", black(all), black(hidden))
	}
	if d := hidden.Description; d == nil || len(d.Elements) != 1 || d.Elements[0].Value != "[room]" || d.Elements[0].DrawnFontSize != 10 {
		t.Errorf("hidden, still described: %+v", hidden.Description)
	}
}

// TestRenderInInks draws in the inks asked for, an ink missing in black,
// and in the template's own when none are asked for.
func TestRenderInInks(t *testing.T) {
	red := strings.Replace(tag, `"font_size":10,`, `"font_size":10,"fill":"red",`, 1)
	r := New()
	inks := func(res Result) map[[3]byte]int {
		seen := map[[3]byte]int{}
		for i := 0; i < len(res.Pixels); i += 4 {
			seen[[3]byte(res.Pixels[i:i+3])]++
		}
		return seen
	}
	own := r.Render([]byte(red), []byte(sample), true)
	if own.Palette != labels.PaletteBWR || inks(own)[[3]byte{0xCC, 0, 0}] == 0 {
		t.Errorf("in its own inks, %s: %v", own.Palette, inks(own))
	}
	bw := r.RenderIn(labels.PaletteBW, []byte(red), []byte(sample), true)
	if bw.Palette != labels.PaletteBW || inks(bw)[[3]byte{0, 0, 0}] != inks(own)[[3]byte{0xCC, 0, 0}] || len(inks(bw)) != 2 {
		t.Errorf("in black and white, red drawn black: %v", inks(bw))
	}
}
