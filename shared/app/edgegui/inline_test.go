package edgegui

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestInlinePage(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":      {Data: []byte(`<html><head><link rel="stylesheet" href="uikit/casse.css"></head><body><script src="uikit/casse.js"></script><script src="app.js"></script></body></html>`)},
		"uikit/casse.css": {Data: []byte("body{color:red}")},
		"uikit/casse.js":  {Data: []byte("var a='</script>';")},
		"app.js":          {Data: []byte("go();")},
	}
	p, err := InlinePage(fsys, "index.html")
	if err != nil || strings.Contains(p, `src="`) || strings.Contains(p, "href=") || !strings.Contains(p, "body{color:red}") || !strings.Contains(p, `<\/script>`) {
		t.Fatal(p, err)
	}
}
