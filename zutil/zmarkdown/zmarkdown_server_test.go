//go:build server && !js

// File created by Claude Opus 5.5 (claude-opus-5-5) on behalf of Tor Langballe

package zmarkdown

import (
	"bytes"
	"strings"
	"testing"

	"github.com/torlangballe/zed/zutil/ztesting"
)

func TestHighlight(t *testing.T) {
	const md = "# Stream Setup\n\nUpstream stream, setup and STREAM  SETUP. Stream\nsetup over a line. ståle stream & `stream code`.\n"
	const style = ` style="background:yellow;color:black"`
	for _, c := range []struct {
		highlight, want string
	}{
		{"stream setup", `<h1 id="stream-setup"><mark id="zhighlight">Stream Setup</mark></h1>
<p>Upstream <mark>stream, setup</mark> and <mark>STREAM  SETUP</mark>. Stream<br>
setup over a line. ståle stream &amp; <code>stream code</code>.</p>`}, // a phrase split by a line break isn't found
		{"stream", `<h1 id="stream-setup"><mark id="zhighlight">Stream</mark> Setup</h1>
<p>Upstream <mark>stream</mark>, setup and <mark>STREAM</mark>  SETUP. <mark>Stream</mark><br>
setup over a line. ståle <mark>stream</mark> &amp; <code>stream code</code>.</p>`}, // not inside Upstream or code
		{" (stream) ", `<h1 id="stream-setup"><mark id="zhighlight">Stream</mark> Setup</h1>
<p>Upstream <mark>stream</mark>, setup and <mark>STREAM</mark>  SETUP. <mark>Stream</mark><br>
setup over a line. ståle <mark>stream</mark> &amp; <code>stream code</code>.</p>`},
		{"ståle", `<h1 id="stream-setup">Stream Setup</h1>
<p>Upstream stream, setup and STREAM  SETUP. Stream<br>
setup over a line. <mark id="zhighlight">ståle</mark> stream &amp; <code>stream code</code>.</p>`},
		{"...", `<h1 id="stream-setup">Stream Setup</h1>
<p>Upstream stream, setup and STREAM  SETUP. Stream<br>
setup over a line. ståle stream &amp; <code>stream code</code>.</p>`},
	} {
		m := &MarkdownConverter{Highlight: c.highlight}
		var buf bytes.Buffer
		err := m.ConvertToHTMLFromString(&buf, md, "test")
		ztesting.Equal(t, err, nil, "highlight:", c.highlight)
		out := buf.String()
		body := out[strings.Index(out, "<body>")+len("<body>") : strings.Index(out, "</body>")]
		body = strings.ReplaceAll(strings.TrimSpace(body), "\n\n", "\n")
		body = strings.ReplaceAll(body, style, "")
		ztesting.Equal(t, body, c.want, "highlight:", c.highlight)
	}
}
